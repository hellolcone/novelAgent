// Package tokensvc manages single opaque stateful sessions in Redis with dual timeouts:
//   - IdleTTL (default 6h): sliding expiration renewed on activity
//   - MaxTTL  (default 30d): absolute maximum session lifetime
//
// Single-device login is enforced per user: issuing a new session atomically evicts any
// previous active session for that user and broadcasts a Redis Pub/Sub invalidation event
// so all Gateway L1 caches evict the old token in milliseconds.
package tokensvc

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"

	"novelagent/common/errx"
	"novelagent/common/redisx"
	"novelagent/common/strx"
	"novelagent/common/token"
	"novelagent/user/pb"
)

const (
	sessionPrefix = string(redisx.KeyAuthSession)
	// touchThrottleSeconds 避免极高频回源时重复执行 EXPIRE：剩余 TTL 仅当落后目标超过该阈值才续期。
	touchThrottleSeconds = 60
	// MaxDeviceRunes 限制写入 Redis 会话 JSON 的客户端设备标识最大字符数，防止超大字段挤占 Redis 内存并拖慢每次验签反序列化。
	MaxDeviceRunes = 64
	defaultIdleSec = 6 * 3600       // 默认空闲过期时间：6 小时
	defaultMaxSec  = 30 * 24 * 3600 // 默认最长有效期：30 天
)

func userSessionKey(userID int64) string {
	return redisx.KeyAuthUserSessions.Int64Key(userID)
}

// luaIssueSingleSession 原子执行单点登录签发：
// KEYS[1]: 新会话 key (auth:sess:<newHash>)
// KEYS[2]: 用户当前活跃会话指针 (auth:user:<uid>)
// ARGV[1]: session JSON
// ARGV[2]: 初始 TTL (秒，min(idleTTL, maxTTL))
// ARGV[3]: 新会话哈希 newHash
// ARGV[4]: 用户指针 TTL (秒，maxTTL)
// ARGV[5]: 会话 key 前缀 (auth:sess:)
// 返回值：被踢掉的旧会话哈希（若无则返回空字符串）。
const luaIssueSingleSession = `
local oldHash = redis.call('GET', KEYS[2]) or ''
if oldHash ~= '' and oldHash ~= ARGV[3] then
	redis.call('DEL', ARGV[5] .. oldHash)
end
redis.call('SETEX', KEYS[1], tonumber(ARGV[2]), ARGV[1])
redis.call('SETEX', KEYS[2], tonumber(ARGV[4]), ARGV[3])
return oldHash
`

// luaValidateAndTouch 原子校验会话并按双超时规则滑动续期：
// KEYS[1]: 会话 key (auth:sess:<hash>)
// ARGV[1]: 当前 Unix 秒级时间戳 now
// ARGV[2]: 空闲超时秒数 idleTTL
// ARGV[3]: 续期节流阈值秒数 touchThrottleSeconds
// 返回值：有效时返回 session JSON；无效或已超过绝对有效期时返回空字符串。
const luaValidateAndTouch = `
local raw = redis.call('GET', KEYS[1])
if not raw then
	return ''
end
local ok, rec = pcall(cjson.decode, raw)
if not ok or type(rec) ~= 'table' then
	redis.call('DEL', KEYS[1])
	return ''
end
local now = tonumber(ARGV[1])
local maxExp = tonumber(rec['max_exp'] or 0)
if maxExp <= now then
	redis.call('DEL', KEYS[1])
	return ''
end
local idleTTL = tonumber(ARGV[2])
local remainMax = maxExp - now
local targetTTL = idleTTL
if remainMax < targetTTL then
	targetTTL = remainMax
end
if targetTTL < 1 then
	targetTTL = 1
end
local curTTL = redis.call('TTL', KEYS[1])
local threshold = tonumber(ARGV[3])
if curTTL < 0 or (targetTTL - curTTL) >= threshold then
	redis.call('EXPIRE', KEYS[1], targetTTL)
end
return raw
`

// luaRevokeAllUserSessions 原子吊销用户的活跃会话指针与对应会话本体，
// 返回被吊销的会话哈希（用于广播 Gateway 清理 L1 缓存）。
// KEYS[1]: 用户活跃会话指针 key (auth:user:<userID>)
// ARGV[1]: 会话 key 前缀 ("auth:sess:")
const luaRevokeAllUserSessions = `
local oldHash = redis.call('GET', KEYS[1]) or ''
if oldHash ~= '' then
	redis.call('DEL', ARGV[1] .. oldHash)
end
redis.call('DEL', KEYS[1])
return oldHash
`

// luaRevokeSession 原子删除指定会话，并在其仍为用户当前活跃会话时一并清理用户指针。
// KEYS[1]: 会话 key (auth:sess:<hash>)
// ARGV[1]: 当前会话哈希
// ARGV[2]: 用户指针前缀 (auth:user:)
const luaRevokeSession = `
local raw = redis.call('GET', KEYS[1])
redis.call('DEL', KEYS[1])
if not raw then
	return 0
end
local ok, rec = pcall(cjson.decode, raw)
if ok and type(rec) == 'table' and rec['uid'] then
	local uKey = ARGV[2] .. tostring(rec['uid'])
	if redis.call('GET', uKey) == ARGV[1] then
		redis.call('DEL', uKey)
	end
end
return 1
`

// luaPublish 通过现有 Redis 连接发送 Pub/Sub 广播，避免额外维护发布连接。
const luaPublish = `return redis.call('PUBLISH', KEYS[1], ARGV[1])`

type sessionRecord struct {
	UserID       int64  `json:"uid"`
	Device       string `json:"dev,omitempty"`
	CreatedAt    int64  `json:"iat"`
	MaxExpiresAt int64  `json:"max_exp"`
}

type Service struct {
	Redis   *redis.Redis
	IdleTTL time.Duration
	MaxTTL  time.Duration
}

// ttlSeconds 返回生效的空闲过期秒数与最长有效秒数（未配置时使用默认值，且保证 idleSec <= maxSec）。
func (s *Service) ttlSeconds() (idleSec, maxSec int64) {
	if idleSec = int64(s.IdleTTL.Seconds()); idleSec <= 0 {
		idleSec = defaultIdleSec
	}
	if maxSec = int64(s.MaxTTL.Seconds()); maxSec <= 0 {
		maxSec = defaultMaxSec
	}
	return min(idleSec, maxSec), maxSec
}

// Issue 签发新的单点会话令牌，自动踢掉同一账号之前的在线会话并广播失效。
func (s *Service) Issue(ctx context.Context, userID int64, device string) (*pb.SessionToken, error) {
	rawToken, err := token.New(token.SessionPrefix)
	if err != nil {
		return nil, err
	}
	h := token.Hash(rawToken)

	idleSec, maxSec := s.ttlSeconds()

	now := time.Now().Unix()
	idleExp := now + idleSec
	maxExp := now + maxSec

	recBytes, err := json.Marshal(sessionRecord{
		UserID:       userID,
		Device:       strx.CleanSingleLine(device, MaxDeviceRunes),
		CreatedAt:    now,
		MaxExpiresAt: maxExp,
	})
	if err != nil {
		return nil, err
	}

	res, err := s.Redis.EvalCtx(
		ctx,
		luaIssueSingleSession,
		[]string{sessionPrefix + h, userSessionKey(userID)},
		string(recBytes),
		idleSec,
		h,
		maxSec,
		sessionPrefix,
	)
	if err != nil {
		logx.WithContext(ctx).Errorf("签发会话令牌 Redis 异常 (user_id=%d): %v", userID, err)
		return nil, errx.ErrUnavailable
	}

	if oldHash, _ := res.(string); oldHash != "" && oldHash != h {
		s.publishInvalidate(ctx, redisx.SessionInvalidateEvent{
			TokenHash: oldHash,
		})
	}

	return &pb.SessionToken{
		Token:         rawToken,
		IdleExpiresAt: idleExp,
		MaxExpiresAt:  maxExp,
	}, nil
}

// Validate 校验单点令牌有效性并执行空闲超时滑动续期。
func (s *Service) Validate(ctx context.Context, rawToken string) (userID, maxExpiresAt int64, err error) {
	rawToken = strings.TrimSpace(rawToken)
	if !token.IsValid(rawToken, token.SessionPrefix) {
		return 0, 0, errx.ErrUnauthenticated
	}

	idleSec, _ := s.ttlSeconds()

	res, err := s.Redis.EvalCtx(
		ctx,
		luaValidateAndTouch,
		[]string{sessionPrefix + token.Hash(rawToken)},
		time.Now().Unix(),
		idleSec,
		touchThrottleSeconds,
	)
	if err != nil {
		logx.WithContext(ctx).Errorf("校验会话令牌 Redis 异常: %v", err)
		return 0, 0, errx.ErrUnavailable
	}

	raw, _ := res.(string)
	if raw == "" {
		return 0, 0, errx.ErrUnauthenticated
	}

	var rec sessionRecord
	if err := json.Unmarshal([]byte(raw), &rec); err != nil || rec.UserID == 0 {
		return 0, 0, errx.ErrUnauthenticated
	}
	return rec.UserID, rec.MaxExpiresAt, nil
}

// Revoke 幂等吊销指定令牌并向所有 Gateway 广播 L1 缓存失效事件。
func (s *Service) Revoke(ctx context.Context, rawToken string) error {
	rawToken = strings.TrimSpace(rawToken)
	if !token.IsValid(rawToken, token.SessionPrefix) {
		return nil
	}
	h := token.Hash(rawToken)
	// 使用独立超时上下文避免客户端关闭标签页导致吊销中途因 context canceled 半途而废
	revCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	res, err := s.Redis.EvalCtx(
		revCtx,
		luaRevokeSession,
		[]string{sessionPrefix + h},
		h,
		string(redisx.KeyAuthUserSessions),
	)
	if err != nil {
		logx.WithContext(ctx).Errorf("吊销会话令牌 Redis 异常 (token_hash=%s): %v", h, err)
		return errx.ErrUnavailable
	}
	// 仅当 Redis 中确实存在并删除了该会话时才广播失效事件，避免伪造/已过期令牌放大集群 Pub/Sub 流量
	if redisx.ParseInt64(res) > 0 {
		s.publishInvalidate(revCtx, redisx.SessionInvalidateEvent{
			TokenHash: h,
		})
	}
	return nil
}

// RevokeAll 原子强制吊销指定用户的当前在线会话，并广播给所有 Gateway 清理 L1 缓存（用于账号封禁、锁定等）。
func (s *Service) RevokeAll(ctx context.Context, userID int64) error {
	if userID <= 0 {
		return nil
	}
	revCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()

	res, err := s.Redis.EvalCtx(
		revCtx,
		luaRevokeAllUserSessions,
		[]string{userSessionKey(userID)},
		sessionPrefix,
	)
	if err != nil {
		logx.WithContext(ctx).Errorf("强制吊销用户全端会话 Redis 异常 (user_id=%d): %v", userID, err)
		return errx.ErrUnavailable
	}

	if oldHash, _ := res.(string); oldHash != "" {
		s.publishInvalidate(revCtx, redisx.SessionInvalidateEvent{
			TokenHash: oldHash,
		})
	}
	return nil
}

func (s *Service) publishInvalidate(ctx context.Context, evt redisx.SessionInvalidateEvent) {
	pubCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	if _, err := s.Redis.EvalCtx(
		pubCtx,
		luaPublish,
		[]string{redisx.ChannelAuthSessionInvalidate},
		evt.Marshal(),
	); err != nil {
		logx.WithContext(ctx).Errorf("广播会话失效事件失败 (token_hash=%s): %v", evt.TokenHash, err)
	}
}
