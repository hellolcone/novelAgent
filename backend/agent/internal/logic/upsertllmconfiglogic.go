package logic

import (
	"context"
	"errors"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/llm"
	"novelagent/agent/internal/model"
	"novelagent/agent/internal/service/llmconfig"
	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/dberr"
	"novelagent/common/errx"
)

// UpsertLLMConfigLogic 处理新增或更新用户大模型配置 RPC 请求。
type UpsertLLMConfigLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewUpsertLLMConfigLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertLLMConfigLogic {
	return &UpsertLLMConfigLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertLLMConfig 保存或更新当前用户的大模型配置，API Key 经 AES-256-GCM 加密后入库。
func (l *UpsertLLMConfigLogic) UpsertLLMConfig(in *pb.UpsertLLMConfigReq) (*pb.LLMConfigResp, error) {
	if in.UserId <= 0 {
		return nil, errx.ErrInvalidParam
	}

	preset := strings.ToLower(strings.TrimSpace(in.Preset))
	if preset == "" {
		preset = llmconfig.DefaultPreset
	}
	if utf8.RuneCountInString(preset) > 32 {
		return nil, errx.ErrInvalidParam
	}

	baseURL := strings.TrimRight(strings.TrimSpace(in.BaseUrl), "/")
	chatModel := strings.TrimSpace(in.ChatModel)
	embedDim := in.EmbeddingDimension
	// 若选择了内置厂商预设且未手动填写 BaseURL / ChatModel / EmbeddingDimension，则自动使用后端内置厂商常量
	if p, ok := llm.LookupPreset(preset); ok {
		if baseURL == "" {
			baseURL = p.BaseURL
		}
		if chatModel == "" {
			chatModel = p.DefaultChatModel
		}
		if embedDim <= 0 && p.DefaultEmbedDim > 0 {
			embedDim = int32(p.DefaultEmbedDim)
		}
	}
	if !llmconfig.IsValidHTTPURL(baseURL) || utf8.RuneCountInString(baseURL) > 512 {
		return nil, errx.ErrLLMInvalidBaseURL
	}
	if chatModel == "" || utf8.RuneCountInString(chatModel) > 128 {
		return nil, errx.ErrLLMChatModelRequired
	}

	embedModel := strings.TrimSpace(in.EmbeddingModel)
	if utf8.RuneCountInString(embedModel) > 128 {
		return nil, errx.ErrInvalidParam
	}

	if embedDim <= 0 {
		embedDim = llmconfig.DefaultEmbeddingDimension
	}
	if embedDim < 64 || embedDim > 8192 {
		return nil, errx.ErrLLMEmbedDimInvalid
	}

	// Temperature 允许显式传 0，使用 proto optional presence 区分「未传（默认 0.8）」与「显式传 0」
	temp := llmconfig.DefaultTemperature
	if in.Temperature != nil {
		temp = *in.Temperature
	}
	if math.IsNaN(float64(temp)) || math.IsInf(float64(temp), 0) || temp < 0 || temp > 2 {
		return nil, errx.ErrLLMTempInvalid
	}
	topP := in.TopP
	if math.IsNaN(float64(topP)) || math.IsInf(float64(topP), 0) {
		return nil, errx.ErrLLMTopPInvalid
	}
	if topP <= 0 {
		topP = llmconfig.DefaultTopP
	}
	if topP > 1 {
		return nil, errx.ErrLLMTopPInvalid
	}
	maxTokens := in.MaxTokens
	if maxTokens <= 0 {
		maxTokens = llmconfig.DefaultMaxTokens
	}
	if maxTokens > 131072 {
		return nil, errx.ErrLLMMaxTokensInvalid
	}

	// 读取已有记录，以便在 api_key 留空且未要求清空时保留原加密密钥
	existing, existErr := l.svcCtx.Repo.LLMConfig.FindByUser(l.ctx, in.UserId)
	if existErr != nil && !errors.Is(existErr, dberr.ErrNotFound) {
		return nil, existErr
	}

	var apiKeyEnc string
	var plainKey string
	newKey := strings.TrimSpace(in.ApiKey)
	if !isWithinRunes(newKey, 2048) {
		return nil, errx.ErrInvalidParam
	}
	switch {
	case in.ClearApiKey:
		apiKeyEnc = ""
		plainKey = ""
	case newKey != "":
		enc, err := l.svcCtx.LLMConfig.Encrypt(newKey)
		if err != nil {
			return nil, err
		}
		apiKeyEnc = enc
		plainKey = newKey
	default:
		if existing != nil && existing.APIKeyEnc != "" {
			// 安全校验：切换接口地址 Origin 且未重新填写 API Key 时，禁止沿用旧密钥，防止外泄给新域名
			if !llmconfig.SameOrigin(existing.BaseURL, baseURL) {
				return nil, errx.ErrLLMBaseURLChangedNeedKey
			}
			apiKeyEnc = existing.APIKeyEnc
		}
		if apiKeyEnc != "" {
			var decErr error
			plainKey, decErr = l.svcCtx.LLMConfig.Decrypt(apiKeyEnc)
			if decErr != nil {
				l.Errorf("解密用户 %d 已有 API Key 失败: %v", in.UserId, decErr)
			}
		}
	}

	rec := &model.ConfigLLM{
		UserID:             in.UserId,
		Preset:             preset,
		BaseURL:            baseURL,
		APIKeyEnc:          apiKeyEnc,
		ChatModel:          chatModel,
		EmbeddingModel:     embedModel,
		EmbeddingDimension: embedDim,
		Temperature:        temp,
		TopP:               topP,
		MaxTokens:          maxTokens,
	}

	if err := l.svcCtx.Repo.LLMConfig.Upsert(l.ctx, rec); err != nil {
		return nil, err
	}
	l.svcCtx.LLMConfig.Cache(l.ctx, rec)

	return &pb.LLMConfigResp{Config: configLLMToPB(rec, plainKey)}, nil
}
