package user

import (
	"context"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/threading"

	"novelagent/common/token"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
	"novelagent/user/pb"
)

const (
	logoutRPCTimeout   = 3 * time.Second
	logoutRetryDelay   = 500 * time.Millisecond
	maxLogoutRetryPool = 64
)

// logoutRetrySem 限制后台补偿吊销的最大并发协程数，防止 Redis/RPC 持续故障时堆积无限重试协程。
var logoutRetrySem = make(chan struct{}, maxLogoutRetryPool)

// LogoutLogic 负责处理退出登录的网关转发逻辑。
type LogoutLogic struct {
	logx.Logger
	ctx        context.Context
	svcCtx     *svc.ServiceContext
	retryDelay time.Duration
}

// NewLogoutLogic 创建退出登录逻辑实例。
func NewLogoutLogic(ctx context.Context, svcCtx *svc.ServiceContext) *LogoutLogic {
	return &LogoutLogic{
		Logger:     logx.WithContext(ctx),
		ctx:        ctx,
		svcCtx:     svcCtx,
		retryDelay: logoutRetryDelay,
	}
}

// Logout 立即驱逐本机 L1 缓存并将令牌转发给 user.rpc 吊销：
//   - 若无令牌或格式非法，直接幂等返回成功；
//   - 若下游 Redis / RPC 瞬时抖动失败，记录错误日志并在有界协程池内异步补偿重试 1 次，
//     对外仍返回成功配合 ClearSessionCookie 完成浏览器侧干净退出，避免向退出中的用户弹 500 红字报错。
func (l *LogoutLogic) Logout(sessionToken string) (*types.EmptyResp, error) {
	if !token.IsValid(sessionToken, token.SessionPrefix) {
		return &types.EmptyResp{}, nil
	}

	tokHash := token.Hash(sessionToken)
	if l.svcCtx != nil && l.svcCtx.AuthCache != nil {
		l.svcCtx.AuthCache.InvalidateToken(tokHash)
	}

	if l.svcCtx == nil || l.svcCtx.UserRpc == nil {
		return &types.EmptyResp{}, nil
	}

	rpcCtx, cancel := context.WithTimeout(context.WithoutCancel(l.ctx), logoutRPCTimeout)
	defer cancel()
	if _, err := l.svcCtx.UserRpc.Logout(rpcCtx, &pb.LogoutReq{Token: sessionToken}); err != nil {
		l.Errorf("退出登录同步吊销服务端会话失败，准备异步补偿重试 (token_hash=%s): %v", tokHash, err)
		l.scheduleAsyncRetry(sessionToken, tokHash)
	} else if l.svcCtx.AuthCache != nil {
		// 二次驱逐：关闭“首次驱逐 L1 之后、Redis DEL 完成之前”并发请求将旧会话重新写回 L1 的窗口
		l.svcCtx.AuthCache.InvalidateToken(tokHash)
	}

	return &types.EmptyResp{}, nil
}

func (l *LogoutLogic) scheduleAsyncRetry(sessionToken, tokHash string) {
	select {
	case logoutRetrySem <- struct{}{}:
		delay := l.retryDelay
		userRpc := l.svcCtx.UserRpc
		authCache := l.svcCtx.AuthCache
		threading.GoSafe(func() {
			defer func() { <-logoutRetrySem }()
			if delay > 0 {
				time.Sleep(delay)
			}
			retryCtx, cancel := context.WithTimeout(context.Background(), logoutRPCTimeout)
			defer cancel()
			if _, err := userRpc.Logout(retryCtx, &pb.LogoutReq{Token: sessionToken}); err != nil {
				logx.Errorf("退出登录异步补偿吊销会话仍失败 (token_hash=%s): %v", tokHash, err)
				return
			}
			if authCache != nil {
				authCache.InvalidateToken(tokHash)
			}
		})
	default:
		l.Errorf("退出登录异步补偿队列已满，跳过后台重试 (token_hash=%s)", tokHash)
	}
}
