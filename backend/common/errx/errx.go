// Package errx 统一定义跨服务业务错误、中文提示文案以及 gRPC ↔ HTTP 状态映射。
// 所有对外暴露给前端的业务错误均应在此集中定义；仅用于服务端排障的日志细节仍可在现场构造。
package errx

import (
	"context"
	"errors"
	"net/http"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"novelagent/common/dberr"
)

// 对外展示的统一中文提示文案常量（便于在业务错误、SSE 事件、连接测试等场景复用）。
const (
	DefaultInternalMsg    = "服务内部错误，请稍后重试"
	DefaultUnavailableMsg = "服务暂时不可用，请稍后重试"
	DefaultTimeoutMsg     = "请求超时，请稍后重试"
	DefaultCanceledMsg    = "请求已取消"
	MsgCaptchaRequired    = "请先完成图形验证码校验"

	MsgLLMConfigIncomplete    = "请先在「设置 → 模型配置」中填写接口地址、对话模型与 API Key"
	MsgLLMInvalidBaseURL        = "请填写合法的接口地址（需以 http:// 或 https:// 开头）"
	MsgLLMBaseURLChangedNeedKey = "切换接口地址时请重新填写 API Key"
	MsgLLMPrivateAddressBlocked = "接口地址指向受限内网地址，已拒绝访问"
	MsgLLMChatModelRequired   = "请填写对话模型名称"
	MsgLLMEmbedDimInvalid     = "向量维度需在 64 ~ 8192 之间"
	MsgLLMTempInvalid         = "温度参数需在 0 ~ 2 之间"
	MsgLLMTopPInvalid         = "Top P 参数需在 0 ~ 1 之间"
	MsgLLMMaxTokensInvalid    = "最大输出 tokens 不能超过 131072"
	MsgLLMTestMissingFields   = "请先填写接口地址、对话模型与 API Key"
	MsgLLMUnauthorized        = "模型 API Key 无效或无权限，请检查「设置 → 模型配置」"
	MsgLLMRateLimited         = "模型服务请求过于频繁或额度不足，请稍后重试"
	MsgLLMTimeout             = "模型响应超时，请稍后重试"
	MsgLLMStreamTruncated     = "模型输出意外中断，内容可能不完整，请重试"
	MsgLLMUpstreamUnavailable = "模型服务暂时不可用，请检查接口地址、模型名称或稍后重试"
	MsgLLMCallFailed          = "模型服务调用失败，请稍后重试"
)

// 跨 gRPC 边界传递的标准业务错误（统一中文文案）。
var (
	// 通用错误
	ErrInvalidParam         = status.Error(codes.InvalidArgument, "请求参数不合法")
	ErrUnauthenticated      = status.Error(codes.Unauthenticated, "请先登录")
	ErrCSRFRejected         = status.Error(codes.PermissionDenied, "非法跨站请求，请刷新页面重试")
	ErrNotFound             = status.Error(codes.NotFound, "资源不存在")
	ErrAlreadyExists        = status.Error(codes.AlreadyExists, "数据已存在")
	ErrInternal             = status.Error(codes.Internal, DefaultInternalMsg)
	ErrUnavailable          = status.Error(codes.Unavailable, DefaultUnavailableMsg)
	ErrStreamingUnsupported = status.Error(codes.FailedPrecondition, "当前连接不支持流式响应")
	ErrDuplicateRequest     = status.Error(codes.ResourceExhausted, "请勿重复提交，请稍后再试")
	ErrRateLimited          = status.Error(codes.ResourceExhausted, "请求过于频繁，请稍后再试")

	// 用户与认证域
	ErrEmailExists             = status.Error(codes.AlreadyExists, "该邮箱已注册")
	ErrBadCredentials          = status.Error(codes.Unauthenticated, "邮箱或密码错误")
	ErrTooManyLoginAttempts    = status.Error(codes.ResourceExhausted, "登录尝试过于频繁，请 15 分钟后再试")
	ErrLoginRateLimited        = status.Error(codes.ResourceExhausted, "请求过于频繁，请稍后再试")
	ErrAuthBusy                = status.Error(codes.ResourceExhausted, "请求过于频繁，请稍后再试")
	ErrCaptchaRequired         = status.Error(codes.FailedPrecondition, MsgCaptchaRequired)
	ErrCaptchaInvalid          = status.Error(codes.InvalidArgument, "图形验证码错误或已过期，请重新输入")
	ErrTooManyRegistrations    = status.Error(codes.ResourceExhausted, "当前网络今日注册账号数已达上限，请明天再试")
	ErrTooManyRegisterAttempts = status.Error(codes.ResourceExhausted, "注册请求过于频繁，请 15 分钟后再试")

	// Agent 协作域
	ErrTooManyAgentRuns = status.Error(codes.ResourceExhausted, "当前已有正在执行的 AI 写作任务，请稍候")
	ErrTooManyRoles     = status.Error(codes.InvalidArgument, "单次协作最多选择 5 个角色")

	// LLM 与模型配置域
	ErrLLMConfigIncomplete  = status.Error(codes.InvalidArgument, MsgLLMConfigIncomplete)
	ErrLLMInvalidBaseURL        = status.Error(codes.InvalidArgument, MsgLLMInvalidBaseURL)
	ErrLLMBaseURLChangedNeedKey = status.Error(codes.InvalidArgument, MsgLLMBaseURLChangedNeedKey)
	ErrLLMChatModelRequired = status.Error(codes.InvalidArgument, MsgLLMChatModelRequired)
	ErrLLMEmbedDimInvalid   = status.Error(codes.InvalidArgument, MsgLLMEmbedDimInvalid)
	ErrLLMTempInvalid       = status.Error(codes.InvalidArgument, MsgLLMTempInvalid)
	ErrLLMTopPInvalid       = status.Error(codes.InvalidArgument, MsgLLMTopPInvalid)
	ErrLLMMaxTokensInvalid  = status.Error(codes.InvalidArgument, MsgLLMMaxTokensInvalid)
)

// InvalidParam 构造携带自定义中文说明的参数错误（HTTP 400）。
func InvalidParam(msg string) error {
	return status.Error(codes.InvalidArgument, msg)
}

// HTTPStatusClientClosed 为业界通用的客户端主动取消/关闭连接状态码（Nginx 499），避免被误记为 5xx 告警。
const HTTPStatusClientClosed = 499

// 独立业务错误码定义（0 表示成功；10xxx 表示各类业务/系统错误，与 HTTP 状态码解耦）。
const (
	CodeOK               = 0
	CodeInvalidParam     = 10400
	CodeUnauthenticated  = 10401
	CodePermissionDenied = 10403
	CodeNotFound         = 10404
	CodeAlreadyExists    = 10409
	CodeCaptchaRequired  = 10428
	CodeRateLimited      = 10429
	CodeCanceled         = 10499
	CodeInternal         = 10500
	CodeUnavailable      = 10503
	CodeTimeout          = 10504
)

// grpcStatusProvider 用于穿透 fmt.Errorf("%w", err) 包装提取底层的 gRPC status。
type grpcStatusProvider interface {
	GRPCStatus() *status.Status
}

// ToGRPC 将纯数据层错误（dberr）统一映射为标准 gRPC status 错误；
// 已是 gRPC status 错误（含被 %w 包装的）直接透传；未知底层错误原样返回供网关脱敏。
func ToGRPC(err error) error {
	if err == nil {
		return nil
	}
	var sp grpcStatusProvider
	if errors.As(err, &sp) && sp != nil {
		return sp.GRPCStatus().Err()
	}
	switch {
	case errors.Is(err, dberr.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, dberr.ErrInvalidParam):
		return ErrInvalidParam
	case errors.Is(err, dberr.ErrDuplicate):
		return ErrAlreadyExists
	default:
		return err
	}
}

// UnaryServerInterceptor 自动将 Unary RPC 返回的 dberr 映射为标准 gRPC status 错误。
func UnaryServerInterceptor() grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		resp, err := handler(ctx, req)
		if err != nil {
			return resp, ToGRPC(err)
		}
		return resp, nil
	}
}

// StreamServerInterceptor 自动将 Stream RPC 返回的 dberr 映射为标准 gRPC status 错误。
func StreamServerInterceptor() grpc.StreamServerInterceptor {
	return func(srv any, ss grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		return ToGRPC(handler(srv, ss))
	}
}

// HTTPResult 将 error 映射为（HTTP 状态码, 独立业务码, 可安全展示给前端的中文提示）。
// 支持穿透 %w 包装提取底层 gRPC status；任何非 gRPC 错误或 5xx gRPC 状态码都会自动脱敏为 DefaultInternalMsg。
func HTTPResult(err error) (httpStatus int, bizCode int, msg string) {
	if err == nil {
		return http.StatusOK, CodeOK, ""
	}
	if errors.Is(err, context.Canceled) {
		return HTTPStatusClientClosed, CodeCanceled, DefaultCanceledMsg
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return http.StatusGatewayTimeout, CodeTimeout, DefaultTimeoutMsg
	}
	var st *status.Status
	var sp grpcStatusProvider
	if errors.As(err, &sp) && sp != nil {
		st = sp.GRPCStatus()
	} else {
		var ok bool
		st, ok = status.FromError(err)
		if !ok {
			return http.StatusInternalServerError, CodeInternal, DefaultInternalMsg
		}
	}
	if st == nil {
		return http.StatusInternalServerError, CodeInternal, DefaultInternalMsg
	}
	switch st.Code() {
	case codes.OK:
		return http.StatusOK, CodeOK, ""
	case codes.InvalidArgument:
		return http.StatusBadRequest, CodeInvalidParam, st.Message()
	case codes.FailedPrecondition:
		if st.Message() == MsgCaptchaRequired {
			return http.StatusBadRequest, CodeCaptchaRequired, st.Message()
		}
		return http.StatusBadRequest, CodeInvalidParam, st.Message()
	case codes.Unauthenticated:
		return http.StatusUnauthorized, CodeUnauthenticated, st.Message()
	case codes.PermissionDenied:
		return http.StatusForbidden, CodePermissionDenied, st.Message()
	case codes.NotFound:
		return http.StatusNotFound, CodeNotFound, st.Message()
	case codes.AlreadyExists:
		return http.StatusConflict, CodeAlreadyExists, st.Message()
	case codes.ResourceExhausted:
		return http.StatusTooManyRequests, CodeRateLimited, st.Message()
	case codes.Canceled:
		return HTTPStatusClientClosed, CodeCanceled, DefaultCanceledMsg
	case codes.Unavailable:
		return http.StatusServiceUnavailable, CodeUnavailable, DefaultUnavailableMsg
	case codes.DeadlineExceeded:
		return http.StatusGatewayTimeout, CodeTimeout, DefaultTimeoutMsg
	default:
		return http.StatusInternalServerError, CodeInternal, DefaultInternalMsg
	}
}

// HTTPStatus 将 error 映射为 HTTP 状态码与可安全展示给前端的中文提示。
func HTTPStatus(err error) (int, string) {
	httpStatus, _, msg := HTTPResult(err)
	return httpStatus, msg
}
