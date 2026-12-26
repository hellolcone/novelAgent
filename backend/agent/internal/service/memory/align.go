package memory

import (
	"strings"

	"novelagent/agent/internal/llm"
	"novelagent/agent/internal/model"
)

// AlignStatus 表示当前用户向量配置与小说已绑定向量模型/维度的对齐状态。
type AlignStatus int

const (
	// AlignSkipped 用户当前未配置向量模型，略过向量读写，直接走纯文本/关键词降级。
	AlignSkipped AlignStatus = iota
	// AlignUnbound 用户已配置向量模型，但本书尚未绑定模型/维度，可直接绑定并写入向量。
	AlignUnbound
	// AlignMatched 本书绑定的模型与维度与用户当前配置完全一致，可正常读写向量。
	AlignMatched
	// AlignMismatch 本书已绑定其他模型或维度，禁止混写/混查向量，需提示用户更换模型或覆盖重建。
	AlignMismatch
)

// CheckAlignment 对比小说已绑定的向量模型/维度与用户当前 LLM 配置。
func CheckAlignment(novel *model.Novel, cfg llm.RuntimeConfig) AlignStatus {
	if !cfg.HasEmbedConfig() || cfg.EmbeddingDimension <= 0 {
		return AlignSkipped
	}
	if novel == nil {
		return AlignUnbound
	}
	novelModel := strings.TrimSpace(novel.EmbeddingModel)
	if novelModel == "" || novel.EmbeddingDim <= 0 {
		return AlignUnbound
	}
	if novelModel == strings.TrimSpace(cfg.EmbeddingModel) && int(novel.EmbeddingDim) == cfg.EmbeddingDimension {
		return AlignMatched
	}
	return AlignMismatch
}
