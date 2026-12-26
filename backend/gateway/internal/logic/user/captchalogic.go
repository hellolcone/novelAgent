package user

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
	"novelagent/user/pb"
)

// CaptchaLogic 负责处理图形算术验证码获取的网关转发逻辑。
type CaptchaLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewCaptchaLogic 创建获取验证码逻辑实例。
func NewCaptchaLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CaptchaLogic {
	return &CaptchaLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

// Captcha 透传客户端真实 IP 并调用 user.rpc 生成新的图形算术验证码。
func (l *CaptchaLogic) Captcha() (*types.CaptchaResp, error) {
	r, err := l.svcCtx.UserRpc.GetCaptcha(ctxdata.OutgoingClientIPCtx(l.ctx), &pb.GetCaptchaReq{})
	if err != nil {
		return nil, err
	}
	return &types.CaptchaResp{
		CaptchaId:   r.CaptchaId,
		ImageBase64: r.ImageBase64,
		ExpiresIn:   r.ExpiresIn,
	}, nil
}
