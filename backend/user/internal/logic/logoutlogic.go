package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/user/internal/svc"
	"novelagent/user/pb"
)

// LogoutLogic 处理用户退出登录 RPC 请求。
type LogoutLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewLogoutLogic(ctx context.Context, svcCtx *svc.ServiceContext) *LogoutLogic {
	return &LogoutLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// Logout 注销当前会话令牌并广播失效。
func (l *LogoutLogic) Logout(in *pb.LogoutReq) (*pb.LogoutResp, error) {
	if err := l.svcCtx.Tokens.Revoke(l.ctx, in.Token); err != nil {
		return nil, err
	}
	return &pb.LogoutResp{}, nil
}
