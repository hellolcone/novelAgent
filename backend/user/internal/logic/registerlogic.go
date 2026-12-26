package logic

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/common/ctxdata"
	"novelagent/common/dberr"
	"novelagent/common/errx"
	"novelagent/common/redisx"
	"novelagent/common/strx"
	"novelagent/user/internal/model"
	"novelagent/user/internal/svc"
	"novelagent/user/pb"
)

const (
	// 接入图形人机验证后，单 IP 每日最多成功注册 20 个账号（兼顾同公司/校园网 NAT 共享 IP 场景）
	maxDailyRegistrationsPerIP = 20
	// 单 IP 15 分钟内最多允许 20 次注册请求尝试（挡在 bcrypt 之前，防 CPU 打满）
	maxRegisterTriesPerWindow = 20
	registerTryWindowSec      = 15 * 60
	// 每日注册计数 Key TTL（25 小时，覆盖跨时区/整日自然周期）
	dailyRegisterKeyTTLSec = 25 * 3600
	// 签发初始 Redis 会话的最大等待时长
	registerTokenIssueTimeout = 3 * time.Second
)

// RegisterLogic 处理新用户注册 RPC 请求。
type RegisterLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewRegisterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RegisterLogic {
	return &RegisterLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// Register 校验邮箱与密码合法性、执行单 IP 每日注册限流（20 个/天）与短窗防刷（15 分钟 20 次），
// 创建用户记录（同步写入初始安全登录 IP 与时间）并签发初始登录令牌。
func (l *RegisterLogic) Register(in *pb.RegisterReq) (*pb.RegisterResp, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if !strx.ValidText(email, maxEmailRunes) {
		return nil, errx.ErrInvalidParam
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return nil, errx.ErrInvalidParam
	}
	if len(in.Password) < minPasswordBytes || len(in.Password) > maxPasswordBytes {
		return nil, errx.ErrInvalidParam
	}

	username := strings.TrimSpace(in.Username)
	if username == "" {
		prefix := strings.SplitN(email, "@", 2)[0]
		username = strx.TruncateRunes(prefix, maxUsernameRunes)
	} else if !strx.WithinRunes(username, maxUsernameRunes) {
		return nil, errx.ErrInvalidParam
	}

	clientIP := sanitizeClientIP(ctxdata.ClientIPFromIncoming(l.ctx))

	// 1. 强制一次性核销图形算术验证码（挡在配额预占、bcrypt 与数据库建号之前，填错验证码不消耗当日配额）
	if err := l.svcCtx.Captcha.Verify(l.ctx, in.CaptchaId, in.CaptchaCode); err != nil {
		return nil, err
	}

	now := time.Now()
	dailyKey := l.dailyRegisterKey(clientIP, now)

	// 2. 在高开销 bcrypt 之前执行 15 分钟防刷与单 IP 每日注册上限原子占位
	dailyReserved, err := l.acquireRegisterQuota(clientIP, dailyKey)
	if err != nil {
		return nil, err
	}

	hash, err := generatePasswordHashWithLimit(l.ctx, []byte(in.Password))
	if err != nil {
		if dailyReserved {
			l.releaseDailyRegisterQuota(dailyKey)
		}
		return nil, err
	}

	user := &model.User{
		Email:        email,
		Username:     username,
		PasswordHash: string(hash),
		Status:       1,
		LastLoginIP:  clientIP,
		LastLoginAt:  &now,
	}
	var refundFn func()
	if dailyReserved {
		refundFn = func() { l.releaseDailyRegisterQuota(dailyKey) }
	}
	session, err := createUserAndIssueSession(
		l.ctx,
		l.svcCtx.Repo.User.Create,
		l.svcCtx.Tokens.Issue,
		refundFn,
		user,
	)
	if err != nil {
		return nil, err
	}
	return &pb.RegisterResp{User: toUserInfo(user), Session: session}, nil
}

// createUserAndIssueSession 先提交用户入库事务，再在事务外调用 Redis 签发初始会话：
//   - 避免 PG 事务跨越外部 Redis 网络 I/O 长期占用连接池与唯一索引锁；
//   - 若邮箱唯一索引冲突或建号失败，归还当日 IP 注册配额并映射 ErrEmailExists；
//   - 若建号已成功但 Redis 签发会话失败，用户记录保留（前端可直接登录，不退还已消耗的建号配额）。
func createUserAndIssueSession(
	ctx context.Context,
	createUser func(ctx context.Context, user *model.User) error,
	issueToken func(ctx context.Context, userID int64, device string) (*pb.SessionToken, error),
	releaseQuota func(),
	user *model.User,
) (*pb.SessionToken, error) {
	if err := createUser(ctx, user); err != nil {
		if releaseQuota != nil {
			releaseQuota()
		}
		if errors.Is(err, dberr.ErrDuplicate) {
			return nil, errx.ErrEmailExists
		}
		return nil, err
	}

	issueCtx, cancel := context.WithTimeout(ctx, registerTokenIssueTimeout)
	defer cancel()
	session, err := issueToken(issueCtx, user.ID, "")
	if err != nil {
		return nil, err
	}
	return session, nil
}

func (l *RegisterLogic) dailyRegisterKey(clientIP string, now time.Time) string {
	return redisx.KeyAuthRegIP.Key(redisx.HashIP(clientIP) + ":" + now.Format("20060102"))
}

// acquireRegisterQuota 先校验 15 分钟短窗防刷，再原子预占当日注册配额（20 个/天），消除并发 TOCTOU 突破上限。
// Redis 不可用时直接 Fail-Closed 拦截，避免绕过配额向 PG 灌号或出现“PG 已建号但签发会话失败”的半成功状态。
func (l *RegisterLogic) acquireRegisterQuota(clientIP, dailyKey string) (dailyReserved bool, err error) {
	return acquireRegisterQuotaWithEvaler(l.ctx, l.svcCtx.Redis, l.Logger, clientIP, dailyKey)
}

func acquireRegisterQuotaWithEvaler(
	ctx context.Context,
	evaler redisx.Evaler,
	logger logx.Logger,
	clientIP, dailyKey string,
) (dailyReserved bool, err error) {
	// 1. 先检查 15 分钟短窗注册尝试上限（20 次，防恶意高频触发 bcrypt）
	tryKey := redisx.KeyAuthRegTry.Key(redisx.HashIP(clientIP))
	tryAllowed, tryErr := redisx.AcquireFixedWindow(
		ctx,
		evaler,
		tryKey,
		maxRegisterTriesPerWindow,
		registerTryWindowSec,
	)
	if tryErr != nil {
		logger.Errorf("注册短窗防刷 Redis 异常（直接拦截）: %v", tryErr)
		return false, errx.ErrUnavailable
	}
	if !tryAllowed {
		return false, errx.ErrTooManyRegisterAttempts
	}

	// 2. 再原子预占每日成功注册配额（20 个/天），失败时由调用方归还
	dailyAllowed, dailyErr := redisx.AcquireFixedWindow(
		ctx,
		evaler,
		dailyKey,
		maxDailyRegistrationsPerIP,
		dailyRegisterKeyTTLSec,
	)
	if dailyErr != nil {
		logger.Errorf("原子预占单 IP 每日注册配额 Redis 异常（直接拦截）: %v", dailyErr)
		return false, errx.ErrUnavailable
	}
	if !dailyAllowed {
		return false, errx.ErrTooManyRegistrations
	}
	return true, nil
}

func (l *RegisterLogic) releaseDailyRegisterQuota(dailyKey string) {
	releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(l.ctx), 2*time.Second)
	defer cancel()
	if err := redisx.ReleaseFixedWindow(releaseCtx, l.svcCtx.Redis, dailyKey); err != nil {
		l.Errorf("归还单 IP 每日注册配额 Redis 异常: %v", err)
	}
}

// toUserInfo 将数据库 User 模型转换为脱敏后的 protobuf 用户信息结构。
func toUserInfo(u *model.User) *pb.UserInfo {
	return &pb.UserInfo{Id: u.ID, Email: u.Email, Username: u.Username, CreatedAt: u.CreatedAt.Unix()}
}
