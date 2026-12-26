package logic

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/user/internal/svc"
	"novelagent/user/pb"
)

// GetUserLogic 处理按用户 ID 查询用户基础信息 RPC 请求。
type GetUserLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetUserLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetUserLogic {
	return &GetUserLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetUser 按用户 ID 查询并返回脱敏后的用户信息。
func (l *GetUserLogic) GetUser(in *pb.GetUserReq) (*pb.GetUserResp, error) {
	user, err := l.svcCtx.Repo.User.FindByID(l.ctx, in.UserId)
	if err != nil {
		return nil, err
	}
	return &pb.GetUserResp{User: toUserInfo(user)}, nil
}
