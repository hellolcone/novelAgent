package user

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
	"novelagent/user/pb"
)

// RegisterLogic 负责处理用户注册的网关转发与协议转换逻辑。
type RegisterLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewRegisterLogic 创建用户注册逻辑实例。
func NewRegisterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RegisterLogic {
	return &RegisterLogic{Logger: logx.WithContext(ctx), ctx: ctx, svcCtx: svcCtx}
}

// Register 调用 user.rpc 完成邮箱注册（透传客户端 IP 供单 IP 每日注册限流），并将结果转换为 HTTP 响应。
func (l *RegisterLogic) Register(req *types.RegisterReq) (*types.AuthResp, error) {
	r, err := l.svcCtx.UserRpc.Register(ctxdata.OutgoingClientIPCtx(l.ctx), &pb.RegisterReq{
		Email:       req.Email,
		Password:    req.Password,
		Username:    req.Username,
		CaptchaId:   req.CaptchaId,
		CaptchaCode: req.CaptchaCode,
	})
	if err != nil {
		return nil, err
	}
	return &types.AuthResp{User: userInfo(r.User), Session: sessionToken(r.Session)}, nil
}

// userInfo 将 user.rpc 返回的 protobuf UserInfo 转换为网关 HTTP 响应结构。
func userInfo(u *pb.UserInfo) types.UserInfo {
	if u == nil {
		return types.UserInfo{}
	}
	return types.UserInfo{Id: u.Id, Email: u.Email, Username: u.Username, CreatedAt: u.CreatedAt}
}

// sessionToken 将 user.rpc 返回的 protobuf SessionToken 转换为网关 HTTP 响应结构。
func sessionToken(s *pb.SessionToken) types.SessionToken {
	if s == nil {
		return types.SessionToken{}
	}
	return types.SessionToken{
		Token:         s.Token,
		IdleExpiresAt: s.IdleExpiresAt,
		MaxExpiresAt:  s.MaxExpiresAt,
	}
}
