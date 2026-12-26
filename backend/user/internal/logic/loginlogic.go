package logic

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"
	"golang.org/x/crypto/bcrypt"

	"novelagent/common/ctxdata"
	"novelagent/common/dberr"
	"novelagent/common/errx"
	"novelagent/common/redisx"
	"novelagent/common/strx"
	"novelagent/user/internal/svc"
	"novelagent/user/pb"
)

const (
	// 单 IP 每分钟最多允许 15 次登录尝试（挡在查库与 bcrypt 之前）
	maxLoginTriesPerIPMinute = 15
	loginIPTryWindowSec      = 60

	// 单 IP 15 分钟内累计密码错误或未知邮箱试探上限：满 2 次按需触发图形验证码，满 20 次直接封禁该 IP 登录 15 分钟
	loginCaptchaFailThreshold = 2
	maxLoginFailsPerIP        = 20
	loginIPFailWindowSec      = 15 * 60
	loginIPBanSec             = 15 * 60

	// 单账号 15 分钟窗口内连续登录失败上限：满 5 次触发阶梯封禁升级
	maxLoginFailures = 5
	// 连续失败计数时间窗口（15 分钟）
	loginFailWindowSec = 15 * 60
	// 账号临时封禁（1 天 / 7 天）期间，允许最后安全登录 IP（last_login_ip）自救尝试的最大次数
	maxSafeIPRecoveryTries = 3

	// 阶梯封禁时长：第 1 阶 1 天，第 2 阶 7 天，第 3 阶永久封禁（100 年后）
	lockLevel1Duration    = 24 * time.Hour
	lockLevel2Duration    = 7 * 24 * time.Hour
	lockLevel1DurationSec = int(lockLevel1Duration / time.Second)
	lockLevel2DurationSec = int(lockLevel2Duration / time.Second)
	permanentBanYears     = 100

	// Redis 阶梯状态观察期：封禁到期后额外保留 7 天，确保到期未成功登录又错 5 次时可升级到下一阶
	lockObserveExtraSec = 7 * 24 * 3600
	lockLevel1RedisTTL  = lockLevel1DurationSec + lockObserveExtraSec
	lockLevel2RedisTTL  = lockLevel2DurationSec + lockObserveExtraSec
)

// luaCheckAndAcquireIPLogin 在查库与 bcrypt 之前原子检查单 IP 封禁状态、每分钟尝试上限以及是否需要图形验证码：
// KEYS[1]: IP 临时封禁 Key（auth:login:ipban:<ipHash>）
// KEYS[2]: IP 每分钟尝试计数 Key（auth:login:iptry:<ipHash>）
// KEYS[3]: IP 15 分钟累计失败计数 Key（auth:login:ipfail:<ipHash>）
// ARGV[1]: 单 IP 每分钟最大允许尝试次数（15）
// ARGV[2]: 尝试计数窗口秒数（60）
// ARGV[3]: 触发图形验证码的累计失败阈值（2）
// 返回值：
//
//	-1 = 该 IP 因 15 分钟内累计失败满 20 次正处于封禁期
//	 0 = 该 IP 触发单分钟尝试频率上限
//	 1 = 放行（无需图形验证码）
//	 2 = 放行（该 IP 近期失败已达阈值，需先完成图形验证码校验）
const luaCheckAndAcquireIPLogin = `
if redis.call('EXISTS', KEYS[1]) == 1 then
	return -1
end
local cur = tonumber(redis.call('GET', KEYS[2]) or '0')
if cur >= tonumber(ARGV[1]) then
	return 0
end
local nextVal = redis.call('INCR', KEYS[2])
if nextVal == 1 then
	redis.call('EXPIRE', KEYS[2], tonumber(ARGV[2]))
end
local fails = tonumber(redis.call('GET', KEYS[3]) or '0')
if fails >= tonumber(ARGV[3]) then
	return 2
end
return 1
`

// luaRecordIPLoginFailure 原子累加单 IP 15 分钟内登录失败（密码错误或未知邮箱）次数，满 20 次封禁该 IP 15 分钟：
// KEYS[1]: IP 15 分钟累计失败计数 Key（auth:login:ipfail:<ipHash>）
// KEYS[2]: IP 临时封禁标记 Key（auth:login:ipban:<ipHash>）
// ARGV[1]: 触发 IP 封禁的失败次数上限（20）
// ARGV[2]: 失败统计窗口秒数（900）
// ARGV[3]: 封禁持续秒数（900）
// 返回值：1=本次触发 15 分钟 IP 封禁，0=仅累加未触发。
const luaRecordIPLoginFailure = `
local fails = redis.call('INCR', KEYS[1])
if fails == 1 then
	redis.call('EXPIRE', KEYS[1], tonumber(ARGV[2]))
end
if fails >= tonumber(ARGV[1]) then
	redis.call('SETEX', KEYS[2], tonumber(ARGV[3]), '1')
	redis.call('DEL', KEYS[1])
	return 1
end
return 0
`

// luaAcquireSafeIPTry 在账号临时封禁期间，原子校验并递增最后安全登录 IP 的自救尝试次数：
// KEYS[1]: 账号风控 Hash（auth:login:acc:<uid>）
// ARGV[1]: 最大自救次数（3）
// ARGV[2]: 兜底 TTL（秒，避免 Hash 意外缺失时永久残留）
// 返回值：1=允许本次自救验密，0=自救次数已用尽。
const luaAcquireSafeIPTry = `
local cur = tonumber(redis.call('HGET', KEYS[1], 'safe_try') or '0')
if cur >= tonumber(ARGV[1]) then
	return 0
end
redis.call('HINCRBY', KEYS[1], 'safe_try', 1)
local ttl = redis.call('TTL', KEYS[1])
if ttl < tonumber(ARGV[2]) then
	redis.call('EXPIRE', KEYS[1], tonumber(ARGV[2]))
end
return 1
`

// luaRecordAccountFailure 原子记录账号密码错误，并在 15 分钟窗口内满 5 次时升级封禁阶梯：
// KEYS[1]: 账号风控 Hash（auth:login:acc:<uid>）
// ARGV[1]: 当前 Unix 秒级时间戳
// ARGV[2]: 触发升级的失败次数上限（5）
// ARGV[3]: 失败计数窗口秒数（900）
// ARGV[4]: 第 1 阶（1 天锁）Hash 保留秒数（1 天 + 7 天观察期）
// ARGV[5]: 第 2 阶（7 天锁）Hash 保留秒数（7 天 + 7 天观察期）
// ARGV[6]: 第 1 阶封禁时长秒数（86400），用于写入 locked_until 防止并发请求连环升级
// ARGV[7]: 第 2 阶封禁时长秒数（604800），用于写入 locked_until 防止并发请求连环升级
// ARGV[8]: 安全 IP 最大自救次数（3），第 3 阶兜底锁直接置满以禁止自救绕过
// 返回值：
//
//	< 0 = 当前已处于临时封禁期（绝对值为 locked_until Unix 秒级时间戳），直接拦截不再累加或升级
//	  0 = 未满 5 次（仅更新 Redis 计数，不写 PG）
//	  1 = 满 5 次，升级为第 1 阶（封禁 1 天）
//	  2 = 满 5 次，升级为第 2 阶（封禁 7 天）
//	  3 = 满 5 次，升级为第 3 阶（永久封禁；先写 Redis 兜底锁，待 PG Ban 落盘成功后再由 Go 侧清理 Redis）
const luaRecordAccountFailure = `
local now        = tonumber(ARGV[1])
local maxFails   = tonumber(ARGV[2])
local windowSec  = tonumber(ARGV[3])
local ttl1       = tonumber(ARGV[4])
local ttl2       = tonumber(ARGV[5])
local lock1Sec   = tonumber(ARGV[6])
local lock2Sec   = tonumber(ARGV[7])
local maxSafeTry = tonumber(ARGV[8])

local lockedUntil = tonumber(redis.call('HGET', KEYS[1], 'locked_until') or '0')
if lockedUntil > now then
	return -lockedUntil
end

local fail    = tonumber(redis.call('HGET', KEYS[1], 'fail') or '0')
local failExp = tonumber(redis.call('HGET', KEYS[1], 'fail_exp') or '0')
local level   = tonumber(redis.call('HGET', KEYS[1], 'level') or '0')

if failExp == 0 or now > failExp then
	fail = 0
	failExp = now + windowSec
end

fail = fail + 1
if fail < maxFails then
	redis.call('HSET', KEYS[1], 'fail', fail, 'fail_exp', failExp)
	local curTTL = redis.call('TTL', KEYS[1])
	if curTTL < windowSec then
		redis.call('EXPIRE', KEYS[1], windowSec)
	end
	return 0
end

local nextLevel = level + 1
if nextLevel == 1 then
	local untilTs = now + lock1Sec
	redis.call('HSET', KEYS[1], 'level', 1, 'fail', 0, 'fail_exp', 0, 'safe_try', 0, 'locked_until', untilTs)
	redis.call('EXPIRE', KEYS[1], ttl1)
	return 1
elseif nextLevel == 2 then
	local untilTs = now + lock2Sec
	redis.call('HSET', KEYS[1], 'level', 2, 'fail', 0, 'fail_exp', 0, 'safe_try', 0, 'locked_until', untilTs)
	redis.call('EXPIRE', KEYS[1], ttl2)
	return 2
else
	-- 升级第 3 阶永久封禁时不提前 DEL：先写入 7 天兜底锁并耗尽 safe_try，
	-- 只有当 PG Ban 成功落盘后再由调用方显式 DEL，杜绝 PG 写入失败导致账号被“洗白解封”。
	local untilTs = now + lock2Sec
	redis.call('HSET', KEYS[1], 'level', 3, 'fail', 0, 'fail_exp', 0, 'safe_try', maxSafeTry, 'locked_until', untilTs)
	redis.call('EXPIRE', KEYS[1], ttl2)
	return 3
end
`

// dummyPasswordHash 用于邮箱不存在时执行等时长的 bcrypt 比对，降低计时枚举风险。
var dummyPasswordHash = func() []byte {
	h, _ := bcrypt.GenerateFromPassword([]byte("dummy-constant-time-password"), bcrypt.DefaultCost)
	return h
}()

// LoginLogic 处理用户邮箱密码登录 RPC 请求。
type LoginLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewLoginLogic(ctx context.Context, svcCtx *svc.ServiceContext) *LoginLogic {
	return &LoginLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// Login 执行登录鉴权与 IP + 账号双层风控：
//  0. 前置纯 IP 限流（挡在查库与 bcrypt 之前）：单 IP 每分钟最多 15 次尝试；15 分钟累计失败满 20 次封禁该 IP 15 分钟；
//  1. 校验永久封禁状态（PG users.status=0）与临时封禁截止时间（PG users.locked_until）；
//  2. 临时封禁期间仅允许绑定的最后安全登录 IP（last_login_ip）进行最多 3 次自救验密；
//  3. 在并发信号量保护下执行 bcrypt 验密；平时 1~4 次密码错误仅记 Redis，15 分钟内满 5 次按「1 天 → 7 天 → 100 年永久封禁」落盘 PG；
//  4. 登录成功则清零账号级 Redis 风控状态、记录最新安全登录 IP 与时间并签发单点会话令牌。
func (l *LoginLogic) Login(in *pb.LoginReq) (*pb.LoginResp, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if !strx.ValidText(email, maxEmailRunes) || in.Password == "" || len(in.Password) > maxPasswordBytes {
		return nil, errx.ErrBadCredentials
	}

	clientIP := sanitizeClientIP(ctxdata.ClientIPFromIncoming(l.ctx))
	needCaptcha, err := l.checkIPLoginLimit(clientIP)
	if err != nil {
		return nil, err
	}
	// 按需图形验证码核销（挡在查库与 bcrypt 之前，正常用户零打扰，失败 >= 2 次后触发）
	if needCaptcha {
		if strings.TrimSpace(in.CaptchaId) == "" || strings.TrimSpace(in.CaptchaCode) == "" {
			return nil, errx.ErrCaptchaRequired
		}
		if err := l.svcCtx.Captcha.Verify(l.ctx, in.CaptchaId, in.CaptchaCode); err != nil {
			return nil, err
		}
	}
	now := time.Now()

	user, err := l.svcCtx.Repo.User.FindByEmail(l.ctx, email)
	if errors.Is(err, dberr.ErrNotFound) {
		if err := l.recordIPLoginFailure(clientIP); err != nil {
			return nil, err
		}
		// 始终执行等时 dummy bcrypt（前置已有网关/RPC 频率限流、失败>=2 验证码、20次 IP 封禁及 bcryptSem 舱壁），
		// 杜绝中途跳过 dummy bcrypt 暴露 30x 计时侧信道。
		if _, cmpErr := comparePasswordWithLimit(l.ctx, dummyPasswordHash, []byte(in.Password)); cmpErr != nil {
			return nil, cmpErr
		}
		return nil, errx.ErrBadCredentials
	}
	if err != nil {
		return nil, err
	}

	// 1. 永久封禁：任何 IP（含 last_login_ip）一律拒绝；对外统一返回 ErrBadCredentials 防止枚举封禁状态，
	// 并计入单 IP 登录失败次数，防止通过验证码触发差异探测账号封禁状态或绕过 IP 限流。
	if user.Status != 1 {
		if err := l.recordIPLoginFailure(clientIP); err != nil {
			return nil, err
		}
		return nil, errx.ErrBadCredentials
	}

	accKey := redisx.KeyAuthLoginAcc.Int64Key(user.ID)
	var lockedUntil time.Time
	if user.LockedUntil != nil && user.LockedUntil.After(now) {
		lockedUntil = *user.LockedUntil
	} else {
		redisUntil, lockErr := l.getRedisLockedUntil(accKey, now)
		if lockErr != nil {
			return nil, lockErr
		}
		if !redisUntil.IsZero() {
			// 并发触发锁定时 PG 落盘可能滞后几毫秒，优先以 Redis locked_until 拦截在 bcrypt 之前
			lockedUntil = redisUntil
		}
	}
	isTempLocked := !lockedUntil.IsZero()
	isSafeIP := isBoundSafeIP(clientIP, user.LastLoginIP)

	// 2. 临时封禁期（1 天 / 7 天）：陌生 IP 直接拒绝；绑定的最后安全登录 IP 允许最多 3 次自救验密；
	// 拒绝时对外均统一返回 ErrBadCredentials，避免暴露账号存在性及锁定状态。
	if isTempLocked {
		if !isSafeIP {
			if err := l.recordIPLoginFailure(clientIP); err != nil {
				return nil, err
			}
			return nil, errx.ErrBadCredentials
		}
		remainSec := int(time.Until(lockedUntil).Seconds())
		if remainSec < 60 {
			remainSec = 60
		}
		allowRecovery, recErr := l.allowSafeIPRecovery(accKey, remainSec)
		if recErr != nil {
			return nil, recErr
		}
		if !allowRecovery {
			return nil, errx.ErrBadCredentials
		}
	}

	// 3. 在并发信号量保护下校验密码哈希（算力排队超时直接快速失败，不误记为密码错误）
	matched, err := comparePasswordWithLimit(l.ctx, []byte(user.PasswordHash), []byte(in.Password))
	if err != nil {
		return nil, err
	}
	if !matched {
		// 临时封禁期内安全 IP 自救输错密码：已扣减自救次数，不再重复升级账号封禁阶梯
		if !isTempLocked {
			if err := l.recordPasswordMismatch(user.ID, accKey, clientIP, now); err != nil {
				return nil, err
			}
		}
		if err := l.recordIPLoginFailure(clientIP); err != nil {
			return nil, err
		}
		return nil, errx.ErrBadCredentials
	}

	// 4. 验密通过后先在 PG 原子复核 status=1 并落盘最后安全登录信息（防止耗时 bcrypt 期间并发封禁仍被签发 30 天会话或清空 locked_until），
	// 再签发单点会话令牌并清理账号级 Redis 风控计数（保留 IP 级累计失败计数，防止攻击者用合法账号洗白 IP）。
	updated, upErr := l.svcCtx.Repo.User.UpdateLastLogin(l.ctx, user.ID, clientIP, now)
	if upErr != nil {
		return nil, upErr
	}
	if !updated {
		return nil, errx.ErrBadCredentials
	}

	session, err := l.svcCtx.Tokens.Issue(l.ctx, user.ID, in.Device)
	if err != nil {
		return nil, err
	}

	postCtx, cancel := context.WithTimeout(context.WithoutCancel(l.ctx), 2*time.Second)
	defer cancel()
	if _, delErr := l.svcCtx.Redis.DelCtx(postCtx, accKey); delErr != nil {
		l.Errorf("登录成功清理账号风控 Redis 失败 (user_id=%d): %v", user.ID, delErr)
	}

	return &pb.LoginResp{User: toUserInfo(user), Session: session}, nil
}

// isBoundSafeIP 判断本次请求的客户端 IP 是否与账号最后一次安全登录 IP 精确匹配。
func isBoundSafeIP(clientIP, lastLoginIP string) bool {
	return clientIP != "" && lastLoginIP != "" && clientIP == lastLoginIP
}

// checkIPLoginLimit 在查库与 bcrypt 之前校验单 IP 15 分钟封禁状态与每分钟 15 次尝试上限，并返回是否需按需触发图形验证码。
func (l *LoginLogic) checkIPLoginLimit(clientIP string) (bool, error) {
	return checkIPLoginLimitWithEvaler(l.ctx, l.svcCtx.Redis, l.Logger, clientIP)
}

func checkIPLoginLimitWithEvaler(ctx context.Context, evaler redisx.Evaler, logger logx.Logger, clientIP string) (bool, error) {
	if evaler == nil {
		return false, errx.ErrUnavailable
	}
	ipHash := redisx.HashIP(clientIP)
	banKey := redisx.KeyAuthLoginIPBan.Key(ipHash)
	tryKey := redisx.KeyAuthLoginIPTry.Key(ipHash)
	failKey := redisx.KeyAuthLoginIPFail.Key(ipHash)
	res, err := evaler.EvalCtx(
		ctx,
		luaCheckAndAcquireIPLogin,
		[]string{banKey, tryKey, failKey},
		maxLoginTriesPerIPMinute,
		loginIPTryWindowSec,
		loginCaptchaFailThreshold,
	)
	if err != nil {
		logger.Errorf("登录前置单 IP 限流 Redis 异常（直接拦截）: %v", err)
		return false, errx.ErrUnavailable
	}
	switch redisx.ParseInt64(res) {
	case -1:
		return false, errx.ErrTooManyLoginAttempts
	case 0:
		return false, errx.ErrLoginRateLimited
	case 2:
		return true, nil
	default:
		return false, nil
	}
}

// recordIPLoginFailure 累加单 IP 15 分钟内密码错误或未知邮箱次数，满 20 次封禁该 IP 登录 15 分钟；Redis 异常直接返回不可用。
func (l *LoginLogic) recordIPLoginFailure(clientIP string) error {
	return recordIPLoginFailureWithEvaler(l.ctx, l.svcCtx.Redis, l.Logger, clientIP)
}

func recordIPLoginFailureWithEvaler(ctx context.Context, evaler redisx.Evaler, logger logx.Logger, clientIP string) error {
	if evaler == nil {
		return errx.ErrUnavailable
	}
	ipHash := redisx.HashIP(clientIP)
	failKey := redisx.KeyAuthLoginIPFail.Key(ipHash)
	banKey := redisx.KeyAuthLoginIPBan.Key(ipHash)
	res, err := evaler.EvalCtx(
		ctx,
		luaRecordIPLoginFailure,
		[]string{failKey, banKey},
		maxLoginFailsPerIP,
		loginIPFailWindowSec,
		loginIPBanSec,
	)
	if err != nil {
		logger.Errorf("记录单 IP 登录失败计数 Redis 异常（直接拦截）: %v", err)
		return errx.ErrUnavailable
	}
	if redisx.ParseInt64(res) == 1 {
		logger.Slowf("安全审计：单 IP 15 分钟内累计登录失败满 %d 次，已封禁该 IP 登录 15 分钟 ip=%s", maxLoginFailsPerIP, clientIP)
	}
	return nil
}

// allowSafeIPRecovery 原子校验并扣减账号临时封禁期间最后安全登录 IP 的自救机会（最多 3 次）；Redis 异常直接拦截。
func (l *LoginLogic) allowSafeIPRecovery(accKey string, remainSec int) (bool, error) {
	res, err := l.svcCtx.Redis.EvalCtx(
		l.ctx,
		luaAcquireSafeIPTry,
		[]string{accKey},
		maxSafeIPRecoveryTries,
		remainSec,
	)
	if err != nil {
		l.Errorf("安全 IP 自救计数 Redis 异常（直接拦截）key=%s: %v", accKey, err)
		return false, errx.ErrUnavailable
	}
	return redisx.ParseInt64(res) == 1, nil
}

// getRedisLockedUntil 读取 Redis 中记录的临时封禁截止时间，用于拦截并发突发请求在 PG 落盘前进入 bcrypt。
func (l *LoginLogic) getRedisLockedUntil(accKey string, now time.Time) (time.Time, error) {
	raw, err := l.svcCtx.Redis.HgetCtx(l.ctx, accKey, "locked_until")
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return time.Time{}, nil
		}
		l.Errorf("读取账号 Redis locked_until 失败（直接拦截）key=%s: %v", accKey, err)
		return time.Time{}, errx.ErrUnavailable
	}
	ts, parseErr := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if parseErr != nil || ts <= now.Unix() {
		return time.Time{}, nil
	}
	return time.Unix(ts, 0), nil
}

// recordPasswordMismatch 记录密码错误并在满 5 次时按「1 天 → 7 天 → 100 年永久封禁」落盘 PostgreSQL 与安全审计日志。
// Redis 异常时直接返回 ErrUnavailable，防止 Redis 故障窗口内失败不计数或通过 401/500 状态码差异撞库。
func (l *LoginLogic) recordPasswordMismatch(userID int64, accKey, clientIP string, now time.Time) error {
	res, err := l.svcCtx.Redis.EvalCtx(
		l.ctx,
		luaRecordAccountFailure,
		[]string{accKey},
		now.Unix(),
		maxLoginFailures,
		loginFailWindowSec,
		lockLevel1RedisTTL,
		lockLevel2RedisTTL,
		lockLevel1DurationSec,
		lockLevel2DurationSec,
		maxSafeIPRecoveryTries,
	)
	if err != nil {
		l.Errorf("记录账号登录失败 Redis 异常（直接拦截）(user_id=%d): %v", userID, err)
		return errx.ErrUnavailable
	}

	tier := redisx.ParseInt64(res)
	if tier <= 0 {
		// <0 表示并发请求在账号已进入临时封禁期后才完成 bcrypt；0 表示未满 5 次无需落盘 PG
		return nil
	}

	persistAccountLockTier(
		l.ctx,
		l.Logger,
		tier,
		userID,
		accKey,
		clientIP,
		now,
		l.svcCtx.Repo.User.LockUntil,
		l.svcCtx.Repo.User.Ban,
		l.svcCtx.Tokens.RevokeAll,
		func(ctx context.Context, key string) error {
			_, delErr := l.svcCtx.Redis.DelCtx(ctx, key)
			return delErr
		},
	)
	return nil
}

// persistAccountLockTier 使用独立防取消上下文（WithoutCancel）将阶梯封禁落盘至 PostgreSQL 并做一次快速重试：
//   - 防止攻击者算完 bcrypt 后主动掐断连接，利用 ctx.Canceled 逃避 PG 封禁落盘；
//   - 第 3 阶永久封禁仅在 PG Ban 确认落盘成功后才清理 Redis 兜底锁，避免 PG 异常时账号被“洗白解封”。
func persistAccountLockTier(
	parentCtx context.Context,
	logger logx.Logger,
	tier int64,
	userID int64,
	accKey, clientIP string,
	now time.Time,
	lockUntilFn func(ctx context.Context, userID int64, until time.Time) error,
	banFn func(ctx context.Context, userID int64, until time.Time) error,
	revokeAllFn func(ctx context.Context, userID int64) error,
	delAccKeyFn func(ctx context.Context, key string) error,
) {
	persistCtx, cancel := context.WithTimeout(context.WithoutCancel(parentCtx), 3*time.Second)
	defer cancel()

	retryOnce := func(op func(context.Context) error) error {
		if err := op(persistCtx); err == nil {
			return nil
		}
		return op(persistCtx)
	}

	switch tier {
	case 1:
		until := now.Add(lockLevel1Duration)
		if err := retryOnce(func(ctx context.Context) error { return lockUntilFn(ctx, userID, until) }); err != nil {
			logger.Errorf("落盘第 1 阶（1 天）封禁截止时间失败（Redis 兜底锁仍生效）(user_id=%d): %v", userID, err)
		}
		logger.Slowf("安全审计：账号连续失败 5 次触发 1 天封禁 user_id=%d ip=%s locked_until=%s", userID, clientIP, until.Format(time.RFC3339))
	case 2:
		until := now.Add(lockLevel2Duration)
		if err := retryOnce(func(ctx context.Context) error { return lockUntilFn(ctx, userID, until) }); err != nil {
			logger.Errorf("落盘第 2 阶（7 天）封禁截止时间失败（Redis 兜底锁仍生效）(user_id=%d): %v", userID, err)
		}
		logger.Slowf("安全审计：账号连续失败 5 次触发 7 天封禁 user_id=%d ip=%s locked_until=%s", userID, clientIP, until.Format(time.RFC3339))
	case 3:
		until := now.AddDate(permanentBanYears, 0, 0)
		banErr := retryOnce(func(ctx context.Context) error { return banFn(ctx, userID, until) })
		if banErr != nil {
			logger.Errorf("落盘第 3 阶（永久）封禁状态失败，保留 Redis 7 天禁止自救兜底锁 (user_id=%d): %v", userID, banErr)
		} else if delAccKeyFn != nil {
			if delErr := delAccKeyFn(persistCtx, accKey); delErr != nil {
				logger.Errorf("永久封禁落盘后清理 Redis 临时风控 Key 失败 (user_id=%d): %v", userID, delErr)
			}
		}
		if revokeAllFn != nil {
			if err := revokeAllFn(persistCtx, userID); err != nil {
				logger.Errorf("永久封禁吊销全端 Token 失败 (user_id=%d): %v", userID, err)
			}
		}
		logger.Errorf("安全审计：账号触发永久封禁并已吊销全端会话 user_id=%d ip=%s locked_until=%s", userID, clientIP, until.Format(time.RFC3339))
	}
}
