package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/model"
	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/errx"
	"novelagent/common/redisx"
)

// CreateCharacterLogic 处理新建人物卡 RPC 请求。
type CreateCharacterLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewCreateCharacterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateCharacterLogic {
	return &CreateCharacterLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreateCharacter 校验小说归属权后创建人物卡，默认初始化空 JSON 状态对象。
func (l *CreateCharacterLogic) CreateCharacter(in *pb.CreateCharacterReq) (*pb.CharacterResp, error) {
	name := strings.TrimSpace(in.Name)
	if !isValidText(name, maxCharacterNameRunes) {
		return nil, errx.ErrInvalidParam
	}
	if err := checkCreateDedup(l.ctx, l.svcCtx.Redis, redisx.DedupCreateCharacter, in.UserId, in.NovelId, name); err != nil {
		return nil, err
	}
	if _, err := l.svcCtx.Repo.Novel.FindOwned(l.ctx, in.UserId, in.NovelId); err != nil {
		return nil, err
	}

	ch := &model.Character{
		NovelID:       in.NovelId,
		Name:          name,
		Profile:       in.Profile,
		SpeakingStyle: in.SpeakingStyle,
		StateJSON:     "{}",
	}
	if err := l.svcCtx.Repo.Character.Create(l.ctx, ch); err != nil {
		return nil, err
	}
	return &pb.CharacterResp{Character: characterToPB(ch)}, nil
}
