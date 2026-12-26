package llm

import "strings"

// 主流大模型厂商预设标识常量（与前端 settings.ts 中 LLM_PRESETS 的 key 对齐）。
const (
	PresetOpenAI      = "openai"
	PresetDeepSeek    = "deepseek"
	PresetQwen        = "qwen"
	PresetVolcEngine  = "volcengine"
	PresetSiliconFlow = "siliconflow"
	PresetZhipu       = "zhipu"
	PresetMoonshot    = "moonshot"
	PresetCustom      = "custom"
)

// 主流大模型厂商官方 OpenAI 兼容接口地址常量，供后端直接读取或按 preset 自动回填。
const (
	BaseURLOpenAI      = "https://api.openai.com/v1"
	BaseURLDeepSeek    = "https://api.deepseek.com/v1"
	BaseURLQwen        = "https://dashscope.aliyuncs.com/compatible-mode/v1"
	BaseURLVolcEngine  = "https://ark.cn-beijing.volces.com/api/v3"
	BaseURLSiliconFlow = "https://api.siliconflow.cn/v1"
	BaseURLZhipu       = "https://open.bigmodel.cn/api/paas/v4"
	BaseURLMoonshot    = "https://api.moonshot.cn/v1"
)

// ProviderPreset 描述一个内置大模型厂商的预设元信息。
type ProviderPreset struct {
	Key                string // 预设标识（如 deepseek / qwen / openai）
	Label              string // 中文展示名称
	BaseURL            string // 官方 OpenAI 兼容接口地址
	DefaultChatModel   string // 推荐默认对话模型
	DefaultEmbedModel  string // 推荐默认向量模型（为空表示该厂商暂无默认向量模型）
	DefaultEmbedDim    int32  // 推荐默认向量维度
}

var builtinPresets = []ProviderPreset{
	{
		Key:               PresetOpenAI,
		Label:             "OpenAI（官方）",
		BaseURL:           BaseURLOpenAI,
		DefaultChatModel:  "gpt-4o",
		DefaultEmbedModel: "text-embedding-3-small",
		DefaultEmbedDim:   1536,
	},
	{
		Key:              PresetDeepSeek,
		Label:            "DeepSeek",
		BaseURL:          BaseURLDeepSeek,
		DefaultChatModel: "deepseek-chat",
		DefaultEmbedDim:  1536,
	},
	{
		Key:               PresetQwen,
		Label:             "通义千问（DashScope 兼容模式）",
		BaseURL:           BaseURLQwen,
		DefaultChatModel:  "qwen-plus",
		DefaultEmbedModel: "text-embedding-v3",
		DefaultEmbedDim:   1024,
	},
	{
		Key:             PresetVolcEngine,
		Label:           "火山方舟（豆包 / DeepSeek）",
		BaseURL:         BaseURLVolcEngine,
		DefaultEmbedDim: 1536,
	},
	{
		Key:               PresetSiliconFlow,
		Label:             "硅基流动（SiliconFlow）",
		BaseURL:           BaseURLSiliconFlow,
		DefaultChatModel:  "deepseek-ai/DeepSeek-V3",
		DefaultEmbedModel: "BAAI/bge-large-zh-v1.5",
		DefaultEmbedDim:   1024,
	},
	{
		Key:               PresetZhipu,
		Label:             "智谱 AI（BigModel）",
		BaseURL:           BaseURLZhipu,
		DefaultChatModel:  "glm-4-plus",
		DefaultEmbedModel: "embedding-3",
		DefaultEmbedDim:   1024,
	},
	{
		Key:              PresetMoonshot,
		Label:            "月之暗面（Kimi）",
		BaseURL:          BaseURLMoonshot,
		DefaultChatModel: "moonshot-v1-8k",
		DefaultEmbedDim:  1536,
	},
}

var presetByKey = func() map[string]ProviderPreset {
	m := make(map[string]ProviderPreset, len(builtinPresets))
	for _, p := range builtinPresets {
		m[p.Key] = p
	}
	return m
}()

// LookupPreset 按预设标识（忽略大小写与首尾空白）查找内置厂商预设。
func LookupPreset(preset string) (ProviderPreset, bool) {
	p, ok := presetByKey[strings.ToLower(strings.TrimSpace(preset))]
	return p, ok
}
