package logic

import (
	"context"
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"novelagent/agent/internal/llm"
	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/errx"
)

// AssistNovelSettingLogic 处理小说设定与人物卡 AI 润色扩写与灵感构思 RPC 请求。
type AssistNovelSettingLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewAssistNovelSettingLogic(ctx context.Context, svcCtx *svc.ServiceContext) *AssistNovelSettingLogic {
	return &AssistNovelSettingLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// AssistNovelSetting 根据作品上下文与已有草稿，调用用户大模型润色扩写或构思指定栏位。
func (l *AssistNovelSettingLogic) AssistNovelSetting(in *pb.AssistNovelSettingReq) (*pb.AssistNovelSettingResp, error) {
	if in.UserId <= 0 {
		return nil, errx.ErrInvalidParam
	}

	field := strings.TrimSpace(in.Field)
	switch field {
	case "synopsis", "world_setting", "style_guide", "character_profile", "character_speaking_style":
	default:
		return nil, errx.InvalidParam("不支持的设定栏位")
	}

	title := strings.TrimSpace(in.Title)
	genre := strings.TrimSpace(in.Genre)
	synopsis := strings.TrimSpace(in.Synopsis)
	worldSetting := strings.TrimSpace(in.WorldSetting)
	styleGuide := strings.TrimSpace(in.StyleGuide)
	charName := strings.TrimSpace(in.CharacterName)
	charTier := strings.TrimSpace(in.CharacterTier)
	charProfile := strings.TrimSpace(in.CharacterProfile)
	charStyle := strings.TrimSpace(in.CharacterSpeakingStyle)

	if title == "" && genre == "" && synopsis == "" && worldSetting == "" && styleGuide == "" &&
		charName == "" && charProfile == "" && charStyle == "" {
		return nil, errx.InvalidParam("请先填写名称、题材或任意一点构思，再让 AI 帮你扩写")
	}

	cfg, err := l.svcCtx.LLMConfig.Load(l.ctx, in.UserId)
	if err != nil {
		return nil, err
	}
	if !cfg.HasChatConfig() {
		return nil, errx.ErrLLMConfigIncomplete
	}

	sysPrompt, userPrompt := buildSettingAssistPrompts(
		field, title, genre, synopsis, worldSetting, styleGuide,
		charName, charTier, charProfile, charStyle,
	)
	content, err := l.svcCtx.LLM.Chat(l.ctx, cfg, []llm.Message{
		{Role: "system", Content: sysPrompt},
		{Role: "user", Content: userPrompt},
	}, 1200)
	if err != nil {
		l.Errorf("AssistNovelSetting user_id=%d field=%s 调用模型失败: %v", in.UserId, field, err)
		return nil, status.Error(codes.Unavailable, llm.PublicErrorMessage(err))
	}

	return &pb.AssistNovelSettingResp{
		Content: strings.TrimSpace(content),
	}, nil
}

func buildSettingAssistPrompts(
	field, title, genre, synopsis, worldSetting, styleGuide,
	charName, charTier, charProfile, charStyle string,
) (string, string) {
	var ctxParts []string
	if title != "" {
		ctxParts = append(ctxParts, fmt.Sprintf("【作品书名】%s", title))
	}
	if genre != "" {
		ctxParts = append(ctxParts, fmt.Sprintf("【作品题材】%s", genre))
	}
	if field != "synopsis" && synopsis != "" {
		ctxParts = append(ctxParts, fmt.Sprintf("【已有核心故事梗概】\n%s", synopsis))
	}
	if field != "world_setting" && worldSetting != "" {
		ctxParts = append(ctxParts, fmt.Sprintf("【已有世界观与法则】\n%s", worldSetting))
	}
	if field != "style_guide" && styleGuide != "" {
		ctxParts = append(ctxParts, fmt.Sprintf("【已有文风与叙事指南】\n%s", styleGuide))
	}
	if charName != "" {
		ctxParts = append(ctxParts, fmt.Sprintf("【角色姓名/称谓】%s", charName))
	}
	if charTier != "" {
		ctxParts = append(ctxParts, fmt.Sprintf("【角色定位】%s", charTier))
	}
	if field != "character_profile" && charProfile != "" {
		ctxParts = append(ctxParts, fmt.Sprintf("【已有角色身份背景与性格】\n%s", charProfile))
	}
	if field != "character_speaking_style" && charStyle != "" {
		ctxParts = append(ctxParts, fmt.Sprintf("【已有角色说话风格】\n%s", charStyle))
	}
	contextBlock := strings.Join(ctxParts, "\n\n")

	sysPrompt := "你是资深中文长篇小说策划编辑。你的输出将直接填入创作者的作品设定或人物卡表单中，供后续多角色 AI 协作写作参考。" +
		"请直接输出设定正文内容，禁止输出任何开场白、解释说明、总结套话或多余的 Markdown 标题井号（#）。语言凝练、有画面感与戏剧张力。"

	switch field {
	case "synopsis":
		if synopsis != "" {
			return sysPrompt, fmt.Sprintf(
				"%s\n\n【用户当前的故事梗概草稿】\n%s\n\n请保留用户的核心创意、人物与专有名词，将其润色扩写为一份完整、有吸引力的「核心故事梗概」（约 200~380 字）：清晰呈现主角初始处境与核心动机、主线核心矛盾与升级路径，以及终局悬念方向。",
				contextBlock, synopsis,
			)
		}
		return sysPrompt, fmt.Sprintf(
			"%s\n\n请结合以上信息，为这部作品构思一份有吸引力的「核心故事梗概」（约 200~380 字）：包含主角身份与核心动机、打破日常的导火索、主线冲突与成长脉络，以及引人入胜的终局悬念。",
			contextBlock,
		)

	case "world_setting":
		if worldSetting != "" {
			return sysPrompt, fmt.Sprintf(
				"%s\n\n【用户当前的世界观草稿】\n%s\n\n请保留用户的核心设定与专有名词，将其润色扩写为一份条理清晰的「世界观与力量/社会法则」（约 250~450 字）：可分点简述时代背景与主要势力格局、核心力量/科技体系与代价机制、以及故事中不可违背的底层规则。",
				contextBlock, worldSetting,
			)
		}
		return sysPrompt, fmt.Sprintf(
			"%s\n\n请结合以上作品信息，构思一份贴合题材且便于长篇展开的「世界观与力量/社会法则」（约 250~450 字）：包含时代与地理势力格局、核心力量/科技体系及代价限制、以及推动剧情冲突的底层社会或自然铁律。",
			contextBlock,
		)

	case "style_guide":
		if styleGuide != "" {
			return sysPrompt, fmt.Sprintf(
				"%s\n\n【用户当前的文风指南草稿】\n%s\n\n请保留用户的写作偏好，将其润色扩写为一份具体可执行的「文风与叙事指南」（约 120~240 字）：明确叙事视角、节奏与氛围基调、环境与动作描写侧重点、人物对话风格以及需要避免的写作雷区。",
				contextBlock, styleGuide,
			)
		}
		return sysPrompt, fmt.Sprintf(
			"%s\n\n请结合以上作品信息，定制一份具体可执行的「文风与叙事指南」（约 120~240 字）：明确推荐的叙事视角、整体氛围与节奏控制、细节描写侧重点、人物对话质感以及应避免的网文套路。",
			contextBlock,
		)

	case "character_profile":
		if charProfile != "" {
			return sysPrompt, fmt.Sprintf(
				"%s\n\n【用户当前的人物背景与性格草稿】\n%s\n\n请保留用户的核心设定与称谓，将其润色扩写为一份立体鲜活的「身份背景与性格特征」（约 180~320 字）：包含出身来历与外在印象、核心执念与内在反差、能力/实力定位以及与主线剧情的潜在冲突点。",
				contextBlock, charProfile,
			)
		}
		return sysPrompt, fmt.Sprintf(
			"%s\n\n请紧密结合以上作品世界观与角色定位，为该角色构思一份立体鲜活的「身份背景与性格特征」（约 180~320 字）：包含出身来历、鲜明性格与反差感、核心动机/执念以及当前实力或地位定位。",
			contextBlock,
		)

	default: // character_speaking_style
		if charStyle != "" {
			return sysPrompt, fmt.Sprintf(
				"%s\n\n【用户当前的角色说话风格草稿】\n%s\n\n请保留用户的构想，将其润色扩写为一份可直接指导对白创作的「说话风格与口癖台词示例」（约 100~220 字）：概括语气节奏、用词习惯、情绪变化时的说话反差，并附上 2 句极具辨识度的典型台词示例。",
				contextBlock, charStyle,
			)
		}
		return sysPrompt, fmt.Sprintf(
			"%s\n\n请紧密结合该角色的身份、性格与作品基调，设计一份极具辨识度的「说话风格与口癖台词示例」（约 100~220 字）：说明其语气节奏、常用句式或口癖、面对不同对象时的语气变化，并给出 2 句典型台词示例。",
			contextBlock,
		)
	}
}
