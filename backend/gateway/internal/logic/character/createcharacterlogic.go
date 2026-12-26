package character

import (
	"context"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/pb"
	"novelagent/common/ctxdata"
	"novelagent/gateway/internal/svc"
	"novelagent/gateway/internal/types"
)

// CreateCharacterLogic 负责在指定小说下创建人物卡。
type CreateCharacterLogic struct {
	logx.Logger
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewCreateCharacterLogic 创建新建人物卡逻辑实例。
func NewCreateCharacterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateCharacterLogic {
	return &CreateCharacterLogic{
		Logger: logx.WithContext(ctx),
		ctx:    ctx,
		svcCtx: svcCtx,
	}
}

// CreateCharacter 调用 agent.rpc 创建人物卡设定。
func (l *CreateCharacterLogic) CreateCharacter(req *types.CreateCharacterReq) (*types.Character, error) {
	r, err := l.svcCtx.AgentRpc.CreateCharacter(l.ctx, &pb.CreateCharacterReq{
		UserId:        ctxdata.UserID(l.ctx),
		NovelId:       req.NovelId,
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

// characterFromPB 将 protobuf Character 转换为对外 HTTP 响应结构。
func characterFromPB(c *pb.Character) types.Character {
	if c == nil {
		return types.Character{}
	}
	return types.Character{
		Id:            c.Id,
		NovelId:       c.NovelId,
		Name:          c.Name,
		Profile:       c.Profile,
		SpeakingStyle: c.SpeakingStyle,
		StateJson:     c.StateJson,
	}
}
