package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/errx"
)

// UpdateCharacterLogic 处理更新人物卡设定 RPC 请求。
type UpdateCharacterLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpdateCharacterLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpdateCharacterLogic {
	return &UpdateCharacterLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpdateCharacter 单条 SQL 校验归属权并原子更新人物名称、小传与说话风格。
func (l *UpdateCharacterLogic) UpdateCharacter(in *pb.UpdateCharacterReq) (*pb.CharacterResp, error) {
	name := strings.TrimSpace(in.Name)
	if in.UserId <= 0 || in.Id <= 0 || !isValidText(name, maxCharacterNameRunes) {
		return nil, errx.ErrInvalidParam
	}

	ch, err := l.svcCtx.Repo.Character.UpdateOwned(l.ctx, in.UserId, in.Id, name, in.Profile, in.SpeakingStyle)
	if err != nil {
		return nil, err
	}
	return &pb.CharacterResp{Character: characterToPB(ch)}, nil
}
