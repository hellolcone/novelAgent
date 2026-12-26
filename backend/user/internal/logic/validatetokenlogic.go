package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/user/internal/svc"
	"novelagent/user/pb"
)

// ValidateTokenLogic 处理网关鉴权校验访问令牌 RPC 请求。
type ValidateTokenLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewValidateTokenLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ValidateTokenLogic {
	return &ValidateTokenLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ValidateToken 校验单点会话令牌有效性、执行滑动续期并返回用户 ID 与绝对过期时间。
func (l *ValidateTokenLogic) ValidateToken(in *pb.ValidateTokenReq) (*pb.ValidateTokenResp, error) {
	uid, maxExp, err := l.svcCtx.Tokens.Validate(l.ctx, in.Token)
	if err != nil {
		return nil, err
	}
	return &pb.ValidateTokenResp{UserId: uid, MaxExpiresAt: maxExp}, nil
}
