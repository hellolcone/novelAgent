package middleware

import (
	"context"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest"

	"novelagent/common/errx"
	"novelagent/common/redisx"
	"novelagent/common/response"
)

const (
	defaultPublicRateLimit     = 30
	defaultPublicRateWindowSec = 60
	rateLimitRedisTimeout      = 2 * time.Second
)

// RateLimitRule 定义单个公开接口的固定窗口限流规则。
type RateLimitRule struct {
	Limit         int
	WindowSeconds int
}

// goRedisEvaler 将 go-redis/v9 客户端适配为统一的 redisx.Evaler，并强制附加短超时防止 Redis 抖动拖垮网关。
type goRedisEvaler struct {
	rdb     *goredis.Client
	timeout time.Duration
}

// NewGoRedisEvaler 构造带超时保护的 Redis Lua 执行适配器。
func NewGoRedisEvaler(rdb *goredis.Client) redisx.Evaler {
	if rdb == nil {
		return nil
	}
	return &goRedisEvaler{
		rdb:     rdb,
		timeout: rateLimitRedisTimeout,
	}
}

func (g *goRedisEvaler) EvalCtx(ctx context.Context, script string, keys []string, args ...any) (any, error) {
	evalCtx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()
	return g.rdb.Eval(evalCtx, script, keys, args...).Result()
}

// PublicRateLimitMiddleware 为所有无需登录鉴权的公开接口提供统一的按「路由 + IP」固定窗口限流：
//   - 不同公开接口独立计数桶，互不串桶；
//   - 支持配置默认规则并按 "METHOD /path" 精细覆写单路由阈值；
//   - Redis 未配置或执行异常时严格 Fail-Closed，直接返回 HTTP 503 拦截；
//   - 对路径中的纯数字动态段自动归一化为 ":id"，亦可通过 ForRoute 显式指定路由模板，防止路径参数绕过或撑爆 Redis。
type PublicRateLimitMiddleware struct {
	evaler      redisx.Evaler
	extractIP   func(*http.Request) string
	defaultRule RateLimitRule
	routeRules  map[string]RateLimitRule
}

// NewPublicRateLimitMiddleware 构造公开接口统一 IP 限流中间件。
func NewPublicRateLimitMiddleware(
	evaler redisx.Evaler,
	extractIP func(*http.Request) string,
	defaultRule RateLimitRule,
	routeRules map[string]RateLimitRule,
) *PublicRateLimitMiddleware {
	if defaultRule.Limit <= 0 {
		defaultRule.Limit = defaultPublicRateLimit
	}
	if defaultRule.WindowSeconds <= 0 {
		defaultRule.WindowSeconds = defaultPublicRateWindowSec
	}

	normalized := make(map[string]RateLimitRule, len(routeRules))
	for k, rule := range routeRules {
		nk := normalizeConfiguredRouteKey(k)
		if nk == "" {
			continue
		}
		if rule.Limit <= 0 {
			rule.Limit = defaultRule.Limit
		}
		if rule.WindowSeconds <= 0 {
			rule.WindowSeconds = defaultRule.WindowSeconds
		}
		normalized[nk] = rule
	}

	return &PublicRateLimitMiddleware{
		evaler:      evaler,
		extractIP:   extractIP,
		defaultRule: defaultRule,
		routeRules:  normalized,
	}
}

// Handle 实现 go-zero 标准中间件签名，供 @server(middleware: PublicRateLimitMiddleware) 统一挂载。
func (m *PublicRateLimitMiddleware) Handle(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		routeKey := normalizeRouteKey(r.Method, r.URL.Path)
		m.serve(routeKey, next, w, r)
	}
}

// ForRoute 为未来带非数字路径参数（如 /api/public/share/:slug）的公开路由提供显式固定 routeKey 绑定，
// 确保所有参数取值落入同一个限流计数桶，杜绝高基数 Key 绕过与内存膨胀。
func (m *PublicRateLimitMiddleware) ForRoute(routeKey string) rest.Middleware {
	fixedKey := normalizeConfiguredRouteKey(routeKey)
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			key := fixedKey
			if key == "" {
				key = normalizeRouteKey(r.Method, r.URL.Path)
			}
			m.serve(key, next, w, r)
		}
	}
}

func (m *PublicRateLimitMiddleware) serve(routeKey string, next http.HandlerFunc, w http.ResponseWriter, r *http.Request) {
	rule := m.ruleFor(routeKey)
	var clientIP string
	if m.extractIP != nil {
		clientIP = m.extractIP(r)
	}
	redisKey := redisx.KeyGatewayPublicRateLimit.Key(routeKey + ":" + redisx.HashIP(clientIP))

	allowed, err := redisx.AcquireFixedWindow(r.Context(), m.evaler, redisKey, rule.Limit, rule.WindowSeconds)
	if err != nil {
		logx.WithContext(r.Context()).Errorf("公开接口限流 Redis 异常（直接拦截）route=%s ip=%s: %v", routeKey, clientIP, err)
		response.Handle(w, r, nil, errx.ErrUnavailable)
		return
	}
	if !allowed {
		w.Header().Set("Retry-After", strconv.Itoa(rule.WindowSeconds))
		response.Handle(w, r, nil, errx.ErrRateLimited)
		return
	}
	next(w, r)
}

func (m *PublicRateLimitMiddleware) ruleFor(routeKey string) RateLimitRule {
	if rule, ok := m.routeRules[routeKey]; ok {
		return rule
	}
	return m.defaultRule
}

// normalizeConfiguredRouteKey 规范化配置项中的路由键（如 "post /api/auth/login/" -> "POST /api/auth/login"）。
func normalizeConfiguredRouteKey(raw string) string {
	fields := strings.Fields(strings.TrimSpace(raw))
	if len(fields) == 0 {
		return ""
	}
	if len(fields) == 1 {
		return normalizeRoutePath(fields[0])
	}
	return strings.ToUpper(fields[0]) + " " + normalizeRoutePath(fields[1])
}

// normalizeRouteKey 规范化运行时请求路由键，将纯数字路径段折算为 ":id" 作为兜底防高基数保护。
func normalizeRouteKey(method, rawPath string) string {
	return strings.ToUpper(strings.TrimSpace(method)) + " " + normalizeRoutePath(rawPath)
}

func normalizeRoutePath(rawPath string) string {
	cleaned := path.Clean("/" + strings.TrimSpace(rawPath))
	if cleaned == "/" {
		return "/"
	}
	parts := strings.Split(cleaned, "/")
	for i := 1; i < len(parts); i++ {
		if isAllASCIIUnsignedDigits(parts[i]) {
			parts[i] = ":id"
		}
	}
	return strings.Join(parts, "/")
}

func isAllASCIIUnsignedDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
