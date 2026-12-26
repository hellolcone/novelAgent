package character

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// UpdateCharacterLogic 负责更新人物卡设定。
type UpdateCharacterLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewUpdateCharacterLogic 创建更新人物卡逻辑实例。
func NewUpdateCharacterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateCharacterLogic {
	return &UpdateCharacterLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// UpdateCharacter 调用 agent.rpc 更新人物名称、小传与说话风格。
func (l *UpdateCharacterLogic) UpdateCharacter(req *types.UpdateCharacterReq) (*types.Character, error) {
	r, err := l.svcCtx.AgentRpc.UpdateCharacter(l.ctx, &pb.UpdateCharacterReq{
		UserId:        ctxdata.UserID(l.ctx),
		Id:            req.Id,
		Name:          req.Name,
		Profile:       req.Profile,
		SpeakingStyle: req.SpeakingStyle,
	})
	if err != nil {
		return nil, err
	}
	ch := characterFromPB(r.Character)
	return &ch, nil
}
