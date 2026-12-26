package agent

import (
	"context"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/zrpc"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

const assistNovelSettingRPCTimeout = 72 * time.Second

// AssistNovelSettingLogic 负责 AI 润色扩写/构思小说设定的网关转发逻辑。
type AssistNovelSettingLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewAssistNovelSettingLogic 创建 AI 设定扩写逻辑实例。
func NewAssistNovelSettingLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AssistNovelSettingLogic {
	return &AssistNovelSettingLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// AssistNovelSetting 转发请求至 agent.rpc 调用用户配置的大模型进行设定润色扩写或构思。
func (l *AssistNovelSettingLogic) AssistNovelSetting(req *types.AssistNovelSettingReq) (*types.AssistNovelSettingResp, error) {
	r, err := l.svcCtx.AgentRpc.AssistNovelSetting(l.ctx, &pb.AssistNovelSettingReq{
		UserId:                 ctxdata.UserID(l.ctx),
		Field:                  req.Field,
		Title:                  req.Title,
		Genre:                  req.Genre,
		Synopsis:               req.Synopsis,
		WorldSetting:           req.WorldSetting,
		StyleGuide:             req.StyleGuide,
		CharacterName:          req.CharacterName,
		CharacterTier:          req.CharacterTier,
		CharacterProfile:       req.CharacterProfile,
		CharacterSpeakingStyle: req.CharacterSpeakingStyle,
	}, zrpc.WithCallTimeout(assistNovelSettingRPCTimeout))
	if err != nil {
		return nil, err
	}
	return &types.AssistNovelSettingResp{
		Content: r.Content,
	}, nil
}
