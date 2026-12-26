// Package svc 维护网关服务的全局依赖容器（ServiceContext）及公共基础组件。
package svc

import (
	"net/http"
	"strings"
	"sync"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/service"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
	"google.golang.org/grpc"

	agentclient "novelagent/agent/agent"
	"novelagent/common/redisx"
	"novelagent/common/rpcauth"
	"novelagent/gateway/internal/authcache"
	"novelagent/gateway/internal/authcookie"
	"novelagent/gateway/internal/config"
	"novelagent/gateway/internal/middleware"
	userclient "novelagent/user/user"
)

// ServiceContext 是网关进程的全局单例依赖容器（类似 DI 容器），
// 在启动阶段初始化一次，随后注入到所有路由 Handler 与 Logic 中复用。
type ServiceContext struct {
	Config                    config.Config                         // 网关完整配置（来自 etc/gateway.yaml）
	AuthMiddleware            rest.Middleware                       // 登录态鉴权中间件（L1 本地缓存 + UserRpc 校验，兼容 Cookie 与 Bearer）
	PublicRateLimitMiddleware rest.Middleware                       // 公开接口统一 IP 限流中间件（按路由+IP 独立计数，Redis 异常 Fail-Closed）
	PublicRateLimiter         *middleware.PublicRateLimitMiddleware // 限流器实例（供带路径参数的公开路由通过 ForRoute 显式绑定）
	AuthCache                 *authcache.Cache                      // Gateway L1 会话缓存（配合 Redis Pub/Sub 毫秒级踢人）
	UserRpc                   userclient.User                       // 下游用户服务 gRPC 客户端（登录、注册、Token 校验等）
	AgentRpc                  agentclient.Agent                     // 下游写作 Agent 服务 gRPC 客户端（小说、章节、记忆、流式写作等）
	ClientIP                  *ClientIPExtractor                    // 防伪造的真实客户端 IP 提取器（供登录/注册/公开接口限流使用）
	rateLimitRdb              *goredis.Client                       // 网关公开接口限流专用 Redis 客户端（与 Pub/Sub 连接分离）
	sseDrainCh                chan struct{}                         // 优雅停机通知在途 SSE 结束的信号通道（关闭即广播）
	sseDrainMu                sync.Mutex                            // 保护 sseDrainTimer 启停
	sseDrainOnce              sync.Once                             // 确保 BeginSSEDrain 幂等
	sseDrainCloseOnce         sync.Once                             // 确保 sseDrainCh 仅关闭一次
	sseDrainTimer             *time.Timer                           // 多机宽限排水定时器（SSEDrainSeconds > 0 时使用）
}

// NewServiceContext 在网关启动时组装所有全局依赖；若关键配置非法或初始化失败会直接 panic 阻止带病启动。
func NewServiceContext(c config.Config) *ServiceContext {
	// 1. 校验内部 RPC 鉴权密钥是否配置合法（防止使用空密钥或弱密钥启动）。
	rpcauth.MustValidateSecret(c.InternalToken)

	// 2. 解析可信反向代理 IP/CIDR 白名单，构建客户端真实 IP 提取器。
	clientIP := MustNewClientIPExtractor(c.TrustedProxies)

	// 3. 为所有下游 gRPC 调用统一挂载内部鉴权拦截器：
	//    - UnaryClientInterceptor：用于普通一问一答 RPC 请求；
	//    - StreamClientInterceptor：用于流式 RPC 请求（如 RunAgent 实时推流）。
	rpcOpts := []zrpc.ClientOption{
		zrpc.WithUnaryClientInterceptor(rpcauth.UnaryClientInterceptor(c.InternalToken)),
		zrpc.WithDialOption(grpc.WithChainStreamInterceptor(rpcauth.StreamClientInterceptor(c.InternalToken))),
	}

	// 4. 初始化下游 UserRpc 和 AgentRpc 的 gRPC 长连接客户端。
	userRpc := userclient.NewUser(zrpc.MustNewClient(c.UserRpc, rpcOpts...))
	agentRpc := agentclient.NewAgent(zrpc.MustNewClient(c.AgentRpc, rpcOpts...))

	// 5. 初始化 Gateway L1 本地会话缓存并订阅 Redis Pub/Sub 失效频道：
	//    - Mode=pro 生产模式下强制校验 RedisAddr 非空，杜绝漏配导致登出/踢人延迟 30s 失效；
	//    - 开发/测试模式下未配置时输出显式 Error 告警日志，拒绝静默失灵。
	ValidateAuthCacheConf(c.Mode, c.AuthCache)
	localTTL := time.Duration(c.AuthCache.LocalTTLSeconds) * time.Second
	cache := authcache.New(c.AuthCache.MaxEntries, localTTL)
	var rateLimitRdb *goredis.Client
	var rateLimitEvaler redisx.Evaler
	if strings.TrimSpace(c.AuthCache.RedisAddr) != "" {
		subOpts := authcache.SubscriberOptions{
			Addr:      c.AuthCache.RedisAddr,
			Username:  c.AuthCache.RedisUser,
			Password:  c.AuthCache.RedisPass,
			DB:        c.AuthCache.RedisDB,
			EnableTLS: c.AuthCache.RedisTLS,
		}
		cache.StartSubscriberWithOpts(subOpts)
		rateLimitRdb = goredis.NewClient(authcache.BuildRedisOptions(subOpts))
		rateLimitEvaler = middleware.NewGoRedisEvaler(rateLimitRdb)
	} else {
		logx.Errorf("[authcache] AuthCache.RedisAddr 未配置！登出与单点踢人的实时失效广播已禁用，且公开接口限流将 Fail-Closed 拒绝请求")
	}

	routeRules := make(map[string]middleware.RateLimitRule, len(c.PublicRateLimit.Routes))
	for routeKey, rc := range c.PublicRateLimit.Routes {
		routeRules[routeKey] = middleware.RateLimitRule{
			Limit:         rc.Limit,
			WindowSeconds: rc.WindowSeconds,
		}
	}
	publicRateLimiter := middleware.NewPublicRateLimitMiddleware(
		rateLimitEvaler,
		clientIP.Extract,
		middleware.RateLimitRule{
			Limit:         c.PublicRateLimit.DefaultLimit,
			WindowSeconds: c.PublicRateLimit.DefaultWindowSeconds,
		},
		routeRules,
	)

	// 6. 组装并返回全局依赖容器。
	return &ServiceContext{
		Config:                    c,
		AuthMiddleware:            middleware.NewAuthMiddleware(userRpc, cache).Handle,
		PublicRateLimitMiddleware: publicRateLimiter.Handle,
		PublicRateLimiter:         publicRateLimiter,
		AuthCache:                 cache,
		UserRpc:                   userRpc,
		AgentRpc:                  agentRpc,
		ClientIP:                  clientIP,
		rateLimitRdb:              rateLimitRdb,
		sseDrainCh:                make(chan struct{}),
	}
}

// ValidateAuthCacheConf 校验网关会话缓存配置：生产环境（Mode=pro）强制要求配置 RedisAddr 以接收实时失效广播。
func ValidateAuthCacheConf(mode string, conf config.AuthCacheConf) {
	if mode == service.ProMode && strings.TrimSpace(conf.RedisAddr) == "" {
		panic("invalid AuthCache configuration: AuthCache.RedisAddr is required in pro mode for session invalidation")
	}
}

// CookieSecure 判定当前请求下发或清理会话 Cookie 时是否启用 Secure 属性：
// 生产环境（Mode == service.ProMode）或显式配置 CookieSecure=true 时强制开启，
// 其余模式下仅在直连 TLS 或可信代理转发 HTTPS 时开启。
func (s *ServiceContext) CookieSecure(r *http.Request) bool {
	force := s.Config.AuthCache.CookieSecure || s.Config.Mode == service.ProMode
	return authcookie.ResolveSecure(r, force, s.ClientIP.IsTrustedPeer(r))
}

// SSEShutdownCh 返回用于通知活跃 SSE 优雅收尾的只读信号通道；若通道关闭表示已到达 SSE 收尾时刻。
func (s *ServiceContext) SSEShutdownCh() <-chan struct{} {
	if s == nil {
		return nil
	}
	return s.sseDrainCh
}

// BeginSSEDrain 在收到 SIGTERM 优雅停机信号时调用：
//   - SSEDrainSeconds <= 0（单机模式）：立即关闭通道通知所有活跃 SSE 友好结束，使单机重启在 1 秒内完成；
//   - SSEDrainSeconds > 0（多机滚动/蓝绿模式）：先等待宽限秒数让老 SSE 自然写完，到期仍未结束再触发友好收尾。
func (s *ServiceContext) BeginSSEDrain() {
	if s == nil || s.sseDrainCh == nil {
		return
	}
	s.sseDrainOnce.Do(func() {
		if s.Config.SSEDrainSeconds <= 0 {
			s.closeSSEDrainCh()
			return
		}
		drainDur := time.Duration(s.Config.SSEDrainSeconds) * time.Second
		logx.Infof("gateway 进入 SSE 优雅排水期，将在 %s 后通知剩余在途 SSE 收尾", drainDur)
		s.sseDrainMu.Lock()
		s.sseDrainTimer = time.AfterFunc(drainDur, s.closeSSEDrainCh)
		s.sseDrainMu.Unlock()
	})
}

func (s *ServiceContext) closeSSEDrainCh() {
	if s == nil || s.sseDrainCh == nil {
		return
	}
	s.sseDrainCloseOnce.Do(func() {
		close(s.sseDrainCh)
	})
}

// Close 优雅释放网关全局后台资源（如停机定时器、Redis Pub/Sub 订阅与限流连接）。
func (s *ServiceContext) Close() {
	if s == nil {
		return
	}
	s.sseDrainMu.Lock()
	if s.sseDrainTimer != nil {
		s.sseDrainTimer.Stop()
		s.sseDrainTimer = nil
	}
	s.sseDrainMu.Unlock()
	s.closeSSEDrainCh()

	if s.AuthCache != nil {
		s.AuthCache.Close()
	}
	if s.rateLimitRdb != nil {
		_ = s.rateLimitRdb.Close()
	}
}
