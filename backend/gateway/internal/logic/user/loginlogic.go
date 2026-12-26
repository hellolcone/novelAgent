package user

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
	"novelagent/user/pb"
)

// LoginLogic 负责处理用户登录的网关转发逻辑。
type LoginLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewLoginLogic 创建用户登录逻辑实例。
func NewLoginLogic(ctx context.Context, svcCtx *svc.ServiceContext) *LoginLogic {
	return &LoginLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

// Login 调用 user.rpc 校验邮箱与密码并签发单点会话令牌（自动踢掉旧设备，透传客户端 IP 供登录限流使用）。
func (l *LoginLogic) Login(req *types.LoginReq) (*types.AuthResp, error) {
	r, err := l.svcCtx.UserRpc.Login(ctxdata.OutgoingClientIPCtx(l.ctx), &pb.LoginReq{
		Email:       req.Email,
		Password:    req.Password,
		Device:      req.Device,
		CaptchaId:   req.CaptchaId,
		CaptchaCode: req.CaptchaCode,
	})
	if err != nil {
		return nil, err
	}
	return &types.AuthResp{User: userInfo(r.User), Session: sessionToken(r.Session)}, nil
}
