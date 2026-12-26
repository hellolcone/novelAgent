package logic

import (
	"context"
	"errors"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/dberr"
	"novelagent/common/errx"
)

// GetLLMConfigLogic 处理查询用户大模型配置 RPC 请求。
type GetLLMConfigLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetLLMConfigLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetLLMConfigLogic {
	return &GetLLMConfigLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetLLMConfig 查询当前用户的大模型配置（仅返回脱敏 API Key，无记录时返回默认空结构）。
func (l *GetLLMConfigLogic) GetLLMConfig(in *pb.GetLLMConfigReq) (*pb.LLMConfigResp, error) {
	if in.UserId <= 0 {
		return nil, errx.ErrInvalidParam
	}

	rec, err := l.svcCtx.Repo.LLMConfig.FindByUser(l.ctx, in.UserId)
	if errors.Is(err, dberr.ErrNotFound) {
		return &pb.LLMConfigResp{Config: defaultLLMConfigPB()}, nil
	}
	if err != nil {
		return nil, err
	}

	plainKey, decErr := l.svcCtx.LLMConfig.Decrypt(rec.APIKeyEnc)
	if decErr != nil {
		l.Errorf("解密用户 %d 的 API Key 失败: %v", in.UserId, decErr)
		plainKey = ""
	}
	return &pb.LLMConfigResp{Config: configLLMToPB(rec, plainKey)}, nil
}
