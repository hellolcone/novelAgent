package redisx

import (
	"context"
	"errors"
	"strings"

	"novelagent/common/token"
)

// ErrNilEvaler 表示未注入可用的 Redis 客户端（限流链路统一 Fail-Closed）。
var ErrNilEvaler = errors.New("redisx: nil redis evaler")

// Evaler 抽象执行 Redis Lua 脚本的最小接口：
//   - go-zero 的 *redis.Redis 天然满足该接口；
//   - gateway 的 *goredis.Client 可通过极简适配器接入；
//   - 单元测试可直接注入内存 stub 实现零外部依赖离线测试。
type Evaler interface {
	EvalCtx(ctx context.Context, script string, keys []string, args ...any) (any, error)
}

// LuaAcquireFixedWindow 通用单键固定窗口原子限流脚本：
// KEYS[1]: 计数 Key
// ARGV[1]: 窗口内最大允许次数
// ARGV[2]: 首次计数或异常无 TTL 时设置的过期秒数
// 返回值：1=放行，0=已达上限拒绝。
const LuaAcquireFixedWindow = `
local cur = tonumber(redis.call('GET', KEYS[1]) or '0')
if cur >= tonumber(ARGV[1]) then
	return 0
end
local nextVal = redis.call('INCR', KEYS[1])
if nextVal == 1 or redis.call('TTL', KEYS[1]) < 0 then
	redis.call('EXPIRE', KEYS[1],  (ARGV[2]))
end
return 1
`

// LuaReleaseFixedWindow 原子归还固定窗口预占配额：
// 仅当 key 存在且 > 1 时 DECR，等于 1 时直接 DEL，不存在时不做任何操作（杜绝裸 DECR 泄漏无 TTL 的 -1 永久 key）。
const LuaReleaseFixedWindow = `
local cur = tonumber(redis.call('GET', KEYS[1]) or '0')
if cur > 1 then
	return redis.call('DECR', KEYS[1])
elseif cur == 1 then
	redis.call('DEL', KEYS[1])
	return 0
end
return 0
`

// HashIP 对客户端 IP 做统一归一化（TrimSpace，空串归入 "unknown"）并计算 SHA-256 摘要，
// 避免原始 IP 直接暴露在 Redis Key 中，同时保证全后端限流 Key 一致。
func HashIP(clientIP string) string {
	ip := strings.TrimSpace(clientIP)
	if ip == "" {
		ip = "unknown"
	}
	return token.Hash(ip)
}

// AcquireFixedWindow 执行一次原子固定窗口限流占位：
//   - allowed=true, err=nil：允许本次请求放行；
//   - allowed=false, err=nil：已达到窗口上限，应拒绝请求（HTTP 429）；
//   - allowed=false, err!=nil：Redis 异常或未初始化，调用方应 Fail-Closed 拒绝（HTTP 503）。
func AcquireFixedWindow(ctx context.Context, evaler Evaler, key string, limit, windowSec int) (bool, error) {
	if evaler == nil {
		return false, ErrNilEvaler
	}
	if limit <= 0 || windowSec <= 0 {
		return false, nil
	}
	res, err := evaler.EvalCtx(ctx, LuaAcquireFixedWindow, []string{key}, limit, windowSec)
	if err != nil {
		return false, err
	}
	return ParseInt64(res) == 1, nil
}

// ReleaseFixedWindow 原子归还一次固定窗口预占配额（如注册建号失败时退还当日 IP 配额）。
func ReleaseFixedWindow(ctx context.Context, evaler Evaler, key string) error {
	if evaler == nil {
		return ErrNilEvaler
	}
	_, err := evaler.EvalCtx(ctx, LuaReleaseFixedWindow, []string{key})
	return err
}
