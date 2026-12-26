// Package middleware 存放 HTTP 网关层的请求中间件。
package middleware

import (
	"context"
	"net/http"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/common/ctxdata"
	"novelagent/common/errx"
	"novelagent/common/response"
	"novelagent/common/token"
	"novelagent/gateway/internal/authcache"
	"novelagent/gateway/internal/authcookie"
	"novelagent/user/pb"
	userclient "novelagent/user/user"
)

// AuthMiddleware 是登录态鉴权中间件结构体，持有 L1 本地缓存与 UserRpc 客户端。
type AuthMiddleware struct {
	user  userclient.User
	cache *authcache.Cache
}

// NewAuthMiddleware 创建鉴权中间件实例（构造函数），在网关启动阶段注入 UserRpc 与 L1 缓存。
func NewAuthMiddleware(user userclient.User, cache *authcache.Cache) *AuthMiddleware {
	return &AuthMiddleware{user: user, cache: cache}
}

// Handle 包装业务 Handler：
//  1. 按「优先 HttpOnly Cookie (na_sid)，其次 Authorization: Bearer」提取单点会话令牌，并前置零分配校验 sid_<64hex> 格式；
//  2. 先查 Gateway L1 正缓存（30s TTL）与物理隔离负缓存（5s TTL），均未命中时经 singleflight 合并并发并回源 UserRpc 校验与滑动续期；
//  3. 校验通过后将 user_id 与 token 写入请求上下文（ctx）并放行；失败直接返回 401。
func (m *AuthMiddleware) Handle(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rawToken, ok := authcookie.ExtractToken(r)
		if !ok || !token.IsValid(rawToken, token.SessionPrefix) {
			response.Handle(w, r, nil, errx.ErrUnauthenticated)
			return
		}

		loader := func(loadCtx context.Context) (int64, int64, error) {
			resp, err := m.user.ValidateToken(loadCtx, &pb.ValidateTokenReq{Token: rawToken})
			if err != nil {
				return 0, 0, err
			}
			return resp.UserId, resp.MaxExpiresAt, nil
		}

		var (
			userID int64
			err    error
		)
		if m.cache != nil {
			userID, err = m.cache.GetOrLoad(r.Context(), rawToken, loader)
		} else {
			userID, _, err = loader(r.Context())
		}
		if err != nil {
			response.Handle(w, r, nil, err)
			return
		}

		ctx := ctxdata.WithUserID(r.Context(), userID)
		ctx = logx.ContextWithFields(ctx, logx.Field("user_id", userID))
		next(w, r.WithContext(ctx))
	}
}
