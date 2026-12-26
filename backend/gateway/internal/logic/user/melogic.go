package user

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/common/ctxdata"
	"novelagent/common/errx"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
	"novelagent/user/pb"
)

// MeLogic 负责查询当前已登录用户个人资料的网关转发逻辑。
type MeLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewMeLogic 创建获取当前用户信息逻辑实例。
func NewMeLogic(ctx context.Context, svcCtx *svc.ServiceContext) *MeLogic {
	return &MeLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

// Me 从上下文读取已鉴权的 user_id 并调用 user.rpc 查询用户资料。
func (l *MeLogic) Me() (*types.UserInfo, error) {
	r, err := l.svcCtx.UserRpc.GetUser(l.ctx, &pb.GetUserReq{UserId: ctxdata.UserID(l.ctx)})
	if err != nil {
		return nil, err
	}
	if r.User == nil {
		return nil, errx.ErrNotFound
	}
	u := userInfo(r.User)
	return &u, nil
}
