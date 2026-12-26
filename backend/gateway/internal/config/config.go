package config

import (
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/zrpc"
)

type AuthCacheConf struct {
	RedisAddr       string `json:",optional"`      // Redis 地址（host:port）；Mode=pro 生产模式下必填以保障登出/踢人实时生效
	RedisUser       string `json:",optional"`      // Redis 6+ ACL 用户名（可选，云托管 Redis 常用）
	RedisPass       string `json:",optional"`      // Redis 认证密码（可选）
	RedisDB         int    `json:",default=0"`     // Redis 逻辑库编号（默认 0）
	RedisTLS        bool   `json:",default=false"` // 是否启用 TLS 加密连接（对接云厂商托管 Redis 时开启）
	LocalTTLSeconds int    `json:",default=30"`
	MaxEntries      int    `json:",default=50000"`
	CookieSecure    bool   `json:",default=false"`
}

type RouteRateLimitConf struct {
	Limit         int `json:",default=30"`
	WindowSeconds int `json:",default=60"`
}

type PublicRateLimitConf struct {
	DefaultLimit         int                           `json:",default=30"` // 公开接口默认单 IP 窗口上限（次）
	DefaultWindowSeconds int                           `json:",default=60"` // 公开接口默认限流窗口（秒）
	Routes               map[string]RouteRateLimitConf `json:",optional"`   // 可选：按 "METHOD /path" 覆写单个公开接口阈值
}

type Config struct {
	rest.RestConf
	UserRpc         zrpc.RpcClientConf
	AgentRpc        zrpc.RpcClientConf
	InternalToken   string
	TrustedProxies  []string            `json:",optional"`  // 可信反向代理 IP/CIDR 白名单；留空表示直连，忽略 X-Forwarded-For
	AuthCache       AuthCacheConf       `json:",optional"`  // Gateway L1 会话缓存与 Redis Pub/Sub 失效订阅配置
	PublicRateLimit PublicRateLimitConf `json:",optional"`  // 公开接口统一 IP 限流配置（Redis 异常时 Fail-Closed）
	SSEDrainSeconds int                 `json:",default=0"` // 停机时允许在途 SSE 继续自然运行的宽限秒数（单机默认 0 立刻优雅收尾；多机滚动可设为 180）
}
