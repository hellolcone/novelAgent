package logic

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/llm"
	"novelagent/agent/internal/model"
	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/errx"
	"novelagent/common/redisx"
)

const (
	// 防滥用上限：单次指令长度、最多角色数及统一运行总超时（与 gateway agentRouteTimeout 对齐）
	maxInstructionRunes = 4000
	maxRolesPerRun      = 5
	maxRunDuration      = 15 * time.Minute
	// 锁初始 TTL 90s、每 30s 自动续期一次（允许连续 2 次 Redis 抖动不丢锁）；
	// 看门狗绑定 runCtx（15 分钟总超时），进程崩溃后最多 90s 自动释放，业务卡死也不会无限续命。
	agentRunLockTTL           = redisx.DefaultWatchdogTTL
	agentRunLockRenewInterval = redisx.DefaultWatchdogRenewInterval

	// 多角色协作模式
	agentModePipeline   = "pipeline"
	agentModeSupervisor = "supervisor"
)

// runStatus 表示 agent_runs 与 agent_run_steps 的落库执行状态。
type runStatus string

// agentEventType 表示 gRPC Server-Streaming / SSE 推送给前端的事件类型。
type agentEventType string

const (
	// Agent 运行与步骤落库状态
	runStatusRunning  runStatus = "running"
	runStatusDone     runStatus = "done"
	runStatusError    runStatus = "error"
	runStatusCanceled runStatus = "canceled"

	// gRPC Server-Streaming / SSE 推送事件类型
	agentEventRunStart  agentEventType = "run_start"
	agentEventStepStart agentEventType = "step_start"
	agentEventDelta     agentEventType = "delta"
	agentEventStepEnd   agentEventType = "step_end"
	agentEventRunEnd    agentEventType = "run_end"
	agentEventError     agentEventType = "error"
)

// RunAgentLogic 负责编排多角色 AI Agent 协作，并通过 gRPC Server-Streaming 实时推送事件给网关 SSE。
type RunAgentLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewRunAgentLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RunAgentLogic {
	return &RunAgentLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// RunAgent 执行多角色协作流水线（支持 pipeline / supervisor 模式）：
// 1. 校验小说归属权并记录 agent_runs 运行日志；
// 2. 组装小说世界观、文风指南、人物卡、当前章节及召回记忆作为上下文；
// 3. 按选定角色顺序依次调用流式 LLM，将每个角色的增量输出实时推送为 RunAgentEvent。
func (l *RunAgentLogic) RunAgent(in *pb.RunAgentReq, stream pb.Agent_RunAgentServer) (retErr error) {
	instruction := strings.TrimSpace(in.Instruction)
	if !isValidText(instruction, maxInstructionRunes) {
		return errx.ErrInvalidParam
	}
	if len(in.RoleKeys) > maxRolesPerRun {
		return errx.ErrTooManyRoles
	}
	novel, err := l.svcCtx.Repo.Novel.FindOwned(l.ctx, in.UserId, in.NovelId)
	if err != nil {
		return err
	}

	// 统一约束整条多角色流水线的最长总耗时（使用局部 runCtx 透传，避免覆写接收者 l.ctx）
	runCtx, cancelRun := context.WithTimeout(l.ctx, maxRunDuration)
	defer cancelRun()

	// 单用户并发控制（Redis 分布式锁 + 看门狗，故障时 fail-open）
	releaseLock, err := l.acquireAgentRunLock(runCtx, in.UserId)
	if err != nil {
		return err
	}
	defer releaseLock()

	// 读取当前用户的数据库 LLM 配置（方案 A：未配置时直接引导用户前往设置页填写）
	llmCfg, err := l.svcCtx.LLMConfig.Load(runCtx, in.UserId)
	if err != nil {
		return err
	}
	if !llmCfg.HasChatConfig() {
		return errx.ErrLLMConfigIncomplete
	}

	mode := strings.TrimSpace(in.Mode)
	if mode != agentModeSupervisor {
		mode = agentModePipeline
	}

	// 先解析节点再建运行记录，避免节点加载失败留下孤立 agent_runs 行
	roles, err := l.svcCtx.Pipeline.ResolveNodes(runCtx, in.UserId, mode, in.RoleKeys)
	if err != nil {
		return err
	}

	// 创建运行记录，获取持久化 run_id
	run := &model.AgentRun{
		SessionID:   in.SessionId,
		UserID:      in.UserId,
		NovelID:     in.NovelId,
		ChapterID:   in.ChapterId,
		Mode:        mode,
		Instruction: instruction,
		Status:      string(runStatusRunning),
	}
	if err := l.svcCtx.Repo.AgentRun.CreateRun(runCtx, run); err != nil {
		return err
	}

	// 仅在显式错误路径覆写 finalStatus；否则依据 retErr 自动推导 done / canceled / error，避免遗漏分支。
	var finalStatus runStatus
	defer func() {
		status := finalStatus
		if status == "" {
			switch {
			case retErr == nil:
				status = runStatusDone
			case errors.Is(retErr, context.Canceled) || errors.Is(l.ctx.Err(), context.Canceled):
				status = runStatusCanceled
			default:
				status = runStatusError
			}
		}
		updateCtx, cancel := context.WithTimeout(context.WithoutCancel(l.ctx), 5*time.Second)
		defer cancel()
		if err := l.svcCtx.Repo.AgentRun.UpdateRunStatus(updateCtx, run.ID, string(status)); err != nil {
			l.Errorf("更新 Agent 运行状态失败 (run_id=%d status=%s): %v", run.ID, status, err)
		}
	}()

	emit := func(evType agentEventType, ev *pb.RunAgentEvent) error {
		ev.Type = string(evType)
		ev.RunId = run.ID
		return stream.Send(ev)
	}

	// 先推送 run_start 首帧，让网关立即写出 HTTP 200 SSE 响应头并启动心跳保活
	if err := emit(agentEventRunStart, &pb.RunAgentEvent{
		Message: fmt.Sprintf("开始 %s 模式协作，共 %d 个角色", mode, len(roles)),
	}); err != nil {
		return err
	}

	// 组装小说全局背景、人物卡、结构化实体、当前章节及长期记忆上下文
	novelContext := l.buildNovelContext(runCtx, novel, in.UserId, in.ChapterId, llmCfg, instruction)

	var history []stepOutput
	for i, role := range roles {
		stepOut, stopRun, stepErr := l.executeRoleStep(runCtx, run.ID, mode, i, len(roles), role, llmCfg, novelContext, instruction, history, emit)
		if stepErr != nil {
			return stepErr
		}
		if stopRun {
			finalStatus = runStatusError
			return nil
		}
		history = append(history, stepOut)
	}

	// 所有协作角色步骤均已执行并落库完成，先将主运行状态定稿为 done，
	// 避免末尾推送 run_end 瞬间前端断开导致主表被误记为 canceled（与子表全为 done 矛盾）。
	finalStatus = runStatusDone

	// 推送 run_end 事件
	return emit(agentEventRunEnd, &pb.RunAgentEvent{
		Message: "协作完成",
	})
}

// acquireAgentRunLock 获取单用户 RunAgent 并发锁（Redis 异常时 fail-open），返回幂等释放函数。
func (l *RunAgentLogic) acquireAgentRunLock(runCtx context.Context, userID int64) (func(), error) {
	if l.svcCtx.Redis == nil {
		return func() {}, nil
	}
	runLock, acquired, lockErr := redisx.AcquireWithWatchdog(
		runCtx, l.svcCtx.Redis, redisx.AgentRunLockKey(userID),
		agentRunLockTTL, agentRunLockRenewInterval,
	)
	if lockErr != nil {
		l.Errorf("获取 RunAgent 并发锁失败，已降级放行 (user_id=%d): %v", userID, lockErr)
		return func() {}, nil
	}
	if !acquired {
		return nil, errx.ErrTooManyAgentRuns
	}
	return func() {
		if _, err := runLock.Release(); err != nil {
			l.Errorf("释放 RunAgent 并发锁失败 (user_id=%d): %v", userID, err)
		}
	}, nil
}

// executeRoleStep 执行单个协作角色的流式推理、增量推送与步骤落库。
// stopRun=true 表示上游 LLM 错误已通过 error 事件通知前端，调用方应将本次运行记为 error 并正常结束流。
func (l *RunAgentLogic) executeRoleStep(
	runCtx context.Context,
	runID int64,
	mode string,
	stepIdx, totalSteps int,
	role model.PipelineNode,
	llmCfg llm.RuntimeConfig,
	novelContext, instruction string,
	history []stepOutput,
	emit func(agentEventType, *pb.RunAgentEvent) error,
) (out stepOutput, stopRun bool, retErr error) {
	step := int32(stepIdx + 1)
	if err := emit(agentEventStepStart, &pb.RunAgentEvent{
		Role:    role.Key,
		Step:    step,
		Message: role.Name,
	}); err != nil {
		return out, false, err
	}

	messages := buildStepMessages(mode, stepIdx, totalSteps, role, novelContext, instruction, history)
	var sendErr error
	batcher := newDeltaBatcher(deltaFlushInterval, deltaFlushBytes, func(chunk string) error {
		err := emit(agentEventDelta, &pb.RunAgentEvent{
			Role:  role.Key,
			Step:  step,
			Delta: chunk,
		})
		if err != nil {
			sendErr = err
		}
		return err
	})

	content, finishReason, chatErr := l.svcCtx.LLM.StreamChat(runCtx, llmCfg, role.Model, messages, batcher.Push)
	if chatErr == nil {
		if flushErr := batcher.Flush(); flushErr != nil {
			chatErr = flushErr
		}
	}
	if chatErr != nil {
		if errors.Is(runCtx.Err(), context.Canceled) || (sendErr != nil && errors.Is(chatErr, sendErr)) {
			l.saveRunStep(runID, step, role, content, runStatusCanceled)
			if runCtx.Err() != nil {
				return out, false, runCtx.Err()
			}
			return out, false, chatErr
		}
		l.saveRunStep(runID, step, role, content, runStatusError)
		l.Errorf("RunAgent run_id=%d step=%d role=%s LLM 调用失败: %v", runID, step, role.Key, chatErr)
		// 上游 LLM 报错但下游推送通道未断（sendErr == nil）时：
		// 1. 先 Flush 刷出 deltaBatcher 缓冲区内尚未凑满阈值发出的末尾文本，避免前端丢掉最后几个字；
		// 2. 若刷出成功（说明前端连接仍存活），再推送 error 事件通知前端结束。
		if sendErr == nil {
			if flushErr := batcher.Flush(); flushErr == nil {
				_ = emit(agentEventError, &pb.RunAgentEvent{
					Role:    role.Key,
					Step:    step,
					Message: llm.PublicErrorMessage(chatErr),
				})
			}
		}
		return out, true, nil
	}

	l.saveRunStep(runID, step, role, content, runStatusDone)
	stepEndMsg := role.Name
	if finishReason == "length" {
		l.Infof("RunAgent run_id=%d step=%d role=%s 输出触发 max_tokens 上限截断 (finish_reason=length)", runID, step, role.Key)
		stepEndMsg = role.Name + "（已达最大输出长度上限，可在设置中调大 MaxTokens 或继续续写）"
	}
	if err := emit(agentEventStepEnd, &pb.RunAgentEvent{
		Role:    role.Key,
		Step:    step,
		Message: stepEndMsg,
	}); err != nil {
		return out, false, err
	}
	return stepOutput{roleName: role.Name, roleKey: role.Key, content: content}, false, nil
}

// saveRunStep 将单步节点产出持久化到 agent_run_steps，使用 WithoutCancel 保留链路 trace 且确保取消时也能落盘。
func (l *RunAgentLogic) saveRunStep(runID int64, step int32, role model.PipelineNode, content string, status runStatus) {
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(l.ctx), 5*time.Second)
	defer cancel()

	rec := &model.AgentRunStep{
		RunID:    runID,
		Step:     step,
		RoleKey:  role.Key,
		RoleName: role.Name,
		Content:  content,
		Status:   string(status),
	}
	if err := l.svcCtx.Repo.AgentRun.CreateStep(saveCtx, rec); err != nil {
		l.Errorf("保存 Agent 步骤产出失败 (run_id=%d step=%d): %v", runID, step, err)
	}
}
