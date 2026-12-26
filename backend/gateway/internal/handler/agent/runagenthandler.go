package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/threading"
	"github.com/zeromicro/go-zero/rest/httpx"

	"novelagent/agent/pb"
	"novelagent/common/errx"
	"novelagent/common/response"
	"novelagent/gateway/internal/logic/agent"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// sseRunAgentEvent 与前端 web/src/api/sse.ts 约定的 SSE JSON 载荷格式保持一致。
type sseRunAgentEvent struct {
	Type    string `json:"type"`
	RunId   int64  `json:"run_id"`
	Role    string `json:"role"`
	Step    int32  `json:"step"`
	Delta   string `json:"delta"`
	Message string `json:"message"`
}

const (
	runAgentSSETimeout       = 15 * time.Minute
	runAgentSSEHeartbeatFreq = 15 * time.Second
	// 单次 SSE 帧或心跳写入的最大允许耗时：防止 TCP 半开连接或慢读客户端打满发送缓冲区后无限阻塞主协程，
	// 导致上游 LLM 持续生成计费与单用户并发锁无法释放。
	runAgentSSEWriteTimeout = 10 * time.Second
	sseShutdownNotice       = "服务正在更新重启，已生成内容已自动保存，请稍后重试"
)

type streamRecvResult struct {
	ev  *pb.RunAgentEvent
	err error
}

// RunAgentHandler 处理多角色 Agent 协作流式请求：POST /api/novels/:novel_id/agent/run
//
// 该接口不使用普通 JSON 响应，而是将底层 agent.rpc 的 gRPC Server-Streaming
// 实时桥接为 HTTP SSE（Server-Sent Events）事件流推送给前端。
func RunAgentHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// go-zero TimeoutHandler 对 Accept: text/event-stream 会跳过超时包装，此处显式施加 15 分钟兜底超时。
		ctx, cancel := context.WithTimeout(r.Context(), runAgentSSETimeout)
		defer cancel()
		r = r.WithContext(ctx)

		var req types.RunAgentReq
		if err := httpx.Parse(r, &req); err != nil {
			response.Handle(w, r, nil, errx.ErrInvalidParam)
			return
		}

		if _, ok := w.(http.Flusher); !ok {
			response.Handle(w, r, nil, errx.ErrStreamingUnsupported)
			return
		}
		shutdownCh := svcCtx.SSEShutdownCh()
		select {
		case <-shutdownCh:
			response.Handle(w, r, nil, errx.ErrUnavailable)
			return
		default:
		}
		rc := http.NewResponseController(w)

		// 先建立上游 gRPC 流并等待首帧（通常为 run_start）：
		// gRPC Server-Streaming 的前置业务错误（400/404/429 等）在首次 Recv() 时才返回，
		// 在写出 HTTP 200 SSE 响应头之前完成首帧接收，可确保前置校验失败时返回标准 JSON 错误与正确的 HTTP 状态码。
		stream, err := agent.NewRunAgentLogic(r.Context(), svcCtx).RunAgent(&req)
		if err != nil {
			response.Handle(w, r, nil, err)
			return
		}
		firstEv, firstErr := stream.Recv()
		if firstErr != nil {
			if errors.Is(r.Context().Err(), context.Canceled) {
				return
			}
			if errors.Is(firstErr, io.EOF) {
				// 上游流未发任何事件即意外结束，不应返回空 200 OK
				logx.WithContext(ctx).Errorf("runagent stream closed with unexpected EOF before first event")
				response.Handle(w, r, nil, errx.ErrInternal)
				return
			}
			response.Handle(w, r, nil, firstErr)
			return
		}

		// 首帧接收成功后再设置 SSE 标准响应头并禁用反向代理缓冲，确保每个增量 token 立即到达浏览器。
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)
		if err := writeSSE(w, rc, sseEventFromPB(firstEv)); err != nil {
			return
		}

		// 单读协程负责阻塞调用 stream.Recv()，主协程通过 select 独占写入 w 与 flusher：
		// 既避免并发写 http.ResponseWriter 的竞态与回收风险，也能在静默满 15s 时安全发送 SSE 心跳。
		recvCh := make(chan streamRecvResult, 1)
		threading.GoSafeCtx(ctx, func() {
			defer close(recvCh)
			for {
				ev, recvErr := stream.Recv()
				select {
				case recvCh <- streamRecvResult{ev: ev, err: recvErr}:
				case <-ctx.Done():
					return
				}
				if recvErr != nil {
					return
				}
			}
		})

		ticker := time.NewTicker(runAgentSSEHeartbeatFreq)
		defer ticker.Stop()

		for {
			select {
			case res, ok := <-recvCh:
				if !ok || errors.Is(res.err, io.EOF) {
					return
				}
				if res.err != nil {
					// 前端主动点击「停止生成」（AbortController）或关闭页面触发取消，静默结束即可。
					if errors.Is(ctx.Err(), context.Canceled) {
						return
					}
					// 网关总超时（15 分钟）到期时，明确推送一条超时错误事件给前端再结束。
					if errors.Is(ctx.Err(), context.DeadlineExceeded) {
						_ = writeSSE(w, rc, sseRunAgentEvent{
							Type:    "error",
							Message: errx.MsgLLMTimeout,
						})
						return
					}
					code, msg := errx.HTTPStatus(res.err)
					if code >= http.StatusInternalServerError {
						logx.WithContext(ctx).Errorf("runagent stream recv error: %v", res.err)
					}
					_ = writeSSE(w, rc, sseRunAgentEvent{
						Type:    "error",
						Message: msg,
					})
					return
				}

				if err := writeSSE(w, rc, sseEventFromPB(res.ev)); err != nil {
					// 下游连接写入失败时立即退出，触发 defer cancel() 终止上游 LLM 生成
					return
				}
				ticker.Reset(runAgentSSEHeartbeatFreq)

			case <-ticker.C:
				// 静默满 15 秒发送 SSE 注释心跳保活，防止 Nginx/SLB/CDN 空闲断流（前端自动忽略 ":" 开头行）。
				if err := writeAndFlush(w, rc, []byte(": ping\n\n")); err != nil {
					return
				}

			case <-shutdownCh:
				// 网关进入停机收尾阶段：主动告知前端并干净关闭流，触发 defer cancel() 让 agent.rpc 落盘当前已生成内容。
				_ = writeSSE(w, rc, sseRunAgentEvent{
					Type:    "error",
					Message: sseShutdownNotice,
				})
				return

			case <-ctx.Done():
				if errors.Is(ctx.Err(), context.DeadlineExceeded) {
					_ = writeSSE(w, rc, sseRunAgentEvent{
						Type:    "error",
						Message: errx.MsgLLMTimeout,
					})
				}
				return
			}
		}
	}
}

func sseEventFromPB(ev *pb.RunAgentEvent) sseRunAgentEvent {
	return sseRunAgentEvent{
		Type:    ev.Type,
		RunId:   ev.RunId,
		Role:    ev.Role,
		Step:    ev.Step,
		Delta:   ev.Delta,
		Message: ev.Message,
	}
}

// writeSSE 按标准 SSE 帧格式单次写入单个事件并立即 Flush，返回底层写错误以便调用方及时断流止损。
func writeSSE(w http.ResponseWriter, rc *http.ResponseController, ev sseRunAgentEvent) error {
	payload, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	var frame []byte
	if ev.Type != "" {
		frame = fmt.Appendf(frame, "event: %s\n", ev.Type)
	}
	frame = fmt.Appendf(frame, "data: %s\n\n", payload)
	return writeAndFlush(w, rc, frame)
}

// writeAndFlush 在每次写操作前刷新单次写截止时间并立即刷出底层缓冲区，
// 利用 ResponseController.Flush 捕获底层写超时错误，避免慢读/半开连接无限挂起。
func writeAndFlush(w http.ResponseWriter, rc *http.ResponseController, data []byte) error {
	_ = rc.SetWriteDeadline(time.Now().Add(runAgentSSEWriteTimeout))
	if _, err := w.Write(data); err != nil {
		return err
	}
	if err := rc.Flush(); err != nil && !errors.Is(err, http.ErrNotSupported) {
		return err
	}
	return nil
}
