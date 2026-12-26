package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/common/ctxdata"
	"novelagent/user/internal/svc"
	"novelagent/user/pb"
)

// GetCaptchaLogic 处理获取图形算术验证码 RPC 请求。
type GetCaptchaLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetCaptchaLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetCaptchaLogic {
	return &GetCaptchaLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetCaptcha 生成新的图形算术验证码并按客户端 IP 限流（每分钟最多 30 张）。
func (l *GetCaptchaLogic) GetCaptcha(_ *pb.GetCaptchaReq) (*pb.GetCaptchaResp, error) {
	clientIP := ctxdata.ClientIPFromIncoming(l.ctx)
	ch, err := l.svcCtx.Captcha.Generate(l.ctx, clientIP)
	if err != nil {
		return nil, err
	}
	return &pb.GetCaptchaResp{
		CaptchaId:   ch.ID,
		ImageBase64: ch.ImageBase64,
		ExpiresIn:   ch.ExpiresIn,
	}, nil
}
