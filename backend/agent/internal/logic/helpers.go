package logic

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/redis"

	"novelagent/agent/internal/memorysync"
	"novelagent/agent/internal/model"
	"novelagent/agent/internal/service/llmconfig"
	"novelagent/agent/internal/svc"
	"novelagent/agent/pb"
	"novelagent/common/cryptox"
	"novelagent/common/errx"
	"novelagent/common/redisx"
	"novelagent/common/strx"
)

const (
	// 与 agent_schema.sql VARCHAR(N) 约束对齐的统一字段长度上限
	maxNovelTitleRunes     = 200
	maxNovelGenreRunes     = 64
	maxChapterTitleRunes   = 200
	maxChapterOutlineRunes = 10000
	maxChapterContentRunes = 100000
	maxCharacterNameRunes  = 100
	maxEntityNameRunes     = 150
	createDedupTTLSec      = 3
)

// tailRunes 以 O(maxRunes) 从字符串尾部截取最多 maxRunes 个 Unicode 字符，避免对 10 万字正文分配完整 []rune。
func tailRunes(s string, maxRunes int) (tail string, truncated bool) {
	if maxRunes <= 0 || s == "" {
		return "", false
	}
	idx := len(s)
	for n := 0; n < maxRunes && idx > 0; n++ {
		_, size := utf8.DecodeLastRuneInString(s[:idx])
		idx -= size
	}
	return s[idx:], idx > 0
}

// dedupFingerprint 对创建操作的核心业务字段计算 SHA-256 指纹（取前 16 位 hex），用 \x00 分隔防止拼接碰撞。
func dedupFingerprint(parts ...any) string {
	h := sha256.New()
	for i, p := range parts {
		if i > 0 {
			h.Write([]byte{0})
		}
		_, _ = fmt.Fprint(h, p)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// checkCreateDedup 基于 Redis SETNX 实现 3 秒短窗防重（防止连点/弱网重发创建重复记录）。
// 若 Redis 临时不可用，记录错误日志并降级放行（Fail-Open），避免阻塞正常创建。
func checkCreateDedup(ctx context.Context, rds *redis.Redis, action redisx.DedupAction, userID int64, parts ...any) error {
	if rds == nil || userID <= 0 {
		return nil
	}
	key := redisx.AgentDedupKey(action, userID, dedupFingerprint(parts...))
	ok, err := rds.SetnxExCtx(ctx, key, "1", createDedupTTLSec)
	if err != nil {
		logx.WithContext(ctx).Errorf("创建防重 Redis 异常（降级放行）key=%s: %v", key, err)
		return nil
	}
	if !ok {
		return errx.ErrDuplicateRequest
	}
	return nil
}

// isValidText 校验必填文本非空且 Unicode 字符数不超过 maxRunes（委托 strx 早退校验，与 PostgreSQL VARCHAR(N) 语义一致）。
func isValidText(s string, maxRunes int) bool {
	return strx.ValidText(s, maxRunes)
}

// isWithinRunes 校验可选文本的 Unicode 字符数不超过上限（委托 strx 早退校验）。
func isWithinRunes(s string, maxRunes int) bool {
	return strx.WithinRunes(s, maxRunes)
}

// countWords 统计正文有效字数（忽略空格、换行、制表符等空白字符，适配中文小说）。
func countWords(content string) int32 {
	var count int32
	for _, r := range content {
		if !unicode.IsSpace(r) {
			count++
		}
	}
	return count
}

// novelToPB 将数据库 Novel 模型转换为 protobuf 结构。
func novelToPB(n *model.Novel) *pb.Novel {
	if n == nil {
		return nil
	}
	return &pb.Novel{
		Id:             n.ID,
		UserId:         n.UserID,
		Title:          n.Title,
		Genre:          n.Genre,
		Synopsis:       n.Synopsis,
		WorldSetting:   n.WorldSetting,
		StyleGuide:     n.StyleGuide,
		EmbeddingModel: n.EmbeddingModel,
		EmbeddingDim:   n.EmbeddingDim,
		CreatedAt:      n.CreatedAt.Unix(),
		UpdatedAt:      n.UpdatedAt.Unix(),
	}
}

// chapterToPB 将数据库 Chapter 模型转换为 protobuf 结构。
func chapterToPB(c *model.Chapter) *pb.Chapter {
	if c == nil {
		return nil
	}
	return &pb.Chapter{
		Id:        c.ID,
		NovelId:   c.NovelID,
		Seq:       c.Seq,
		Title:     c.Title,
		Outline:   c.Outline,
		Content:   c.Content,
		Summary:   c.Summary,
		WordCount: c.WordCount,
		UpdatedAt: c.UpdatedAt.Unix(),
	}
}

// characterToPB 将数据库 Character 模型转换为 protobuf 结构。
func characterToPB(c *model.Character) *pb.Character {
	if c == nil {
		return nil
	}
	return &pb.Character{
		Id:            c.ID,
		NovelId:       c.NovelID,
		Name:          c.Name,
		Profile:       c.Profile,
		SpeakingStyle: c.SpeakingStyle,
		StateJson:     c.StateJSON,
	}
}

// pipelineNodeToPB 将数据库 PipelineNode 模型转换为 protobuf 结构。
func pipelineNodeToPB(n *model.PipelineNode) *pb.PipelineNode {
	if n == nil {
		return nil
	}
	return &pb.PipelineNode{
		Id:           n.ID,
		Key:          n.Key,
		Name:         n.Name,
		EnName:       n.EnName,
		ShortDesc:    n.ShortDesc,
		SystemPrompt: n.SystemPrompt,
		Model:        n.Model,
		Builtin:      n.Builtin,
		SortOrder:    n.SortOrder,
	}
}

// pipelinePresetToPB 将数据库 PipelinePreset 模型转换为 protobuf 结构。
func pipelinePresetToPB(p *model.PipelinePreset) *pb.PipelinePreset {
	if p == nil {
		return nil
	}
	var nodeKeys []string
	if strings.TrimSpace(p.NodeKeys) != "" {
		_ = json.Unmarshal([]byte(p.NodeKeys), &nodeKeys)
	}
	if nodeKeys == nil {
		nodeKeys = []string{}
	}
	return &pb.PipelinePreset{
		Id:          p.ID,
		PresetKey:   p.PresetKey,
		Name:        p.Name,
		Description: p.Description,
		Mode:        p.Mode,
		NodeKeys:    nodeKeys,
		Builtin:     p.Builtin,
		IsDefault:   p.IsDefault,
		SortOrder:   p.SortOrder,
	}
}

// entityToPB 将数据库 MemoryEntity 模型转换为 protobuf 结构。
func entityToPB(e *model.MemoryEntity) *pb.Entity {
	if e == nil {
		return nil
	}
	return &pb.Entity{
		Id:       e.ID,
		NovelId:  e.NovelID,
		Type:     e.Type,
		Name:     e.Name,
		DataJson: e.DataJSON,
	}
}

// syncChapterMemoryAsync 将章节记忆同步任务投入 ServiceContext 托管的分片后台队列。
func syncChapterMemoryAsync(svcCtx *svc.ServiceContext, userID, novelID, chapterID int64, opts memorysync.Options) {
	if svcCtx == nil || svcCtx.MemorySync == nil || novelID <= 0 || chapterID <= 0 || (!opts.SaveSummary && !opts.SaveChunks) {
		return
	}
	svcCtx.MemorySync.Enqueue(userID, novelID, chapterID, opts)
}

// configLLMToPB 将数据库 ConfigLLM 模型转换为脱敏后的 protobuf 响应结构。
func configLLMToPB(rec *model.ConfigLLM, plainKey string) *pb.LLMConfig {
	if rec == nil {
		return defaultLLMConfigPB()
	}
	trimmedKey := strings.TrimSpace(plainKey)
	return &pb.LLMConfig{
		Preset:             rec.Preset,
		BaseUrl:            rec.BaseURL,
		HasApiKey:          trimmedKey != "",
		ApiKeyMasked:       cryptox.MaskKey(trimmedKey),
		ChatModel:          rec.ChatModel,
		EmbeddingModel:     rec.EmbeddingModel,
		EmbeddingDimension: rec.EmbeddingDimension,
		Temperature:        rec.Temperature,
		TopP:               rec.TopP,
		MaxTokens:          rec.MaxTokens,
		UpdatedAt:          rec.UpdatedAt.Unix(),
	}
}

// defaultLLMConfigPB 构造用户尚未配置大模型时的默认响应结构。
func defaultLLMConfigPB() *pb.LLMConfig {
	return &pb.LLMConfig{
		Preset:             llmconfig.DefaultPreset,
		EmbeddingDimension: llmconfig.DefaultEmbeddingDimension,
		Temperature:        llmconfig.DefaultTemperature,
		TopP:               llmconfig.DefaultTopP,
		MaxTokens:          llmconfig.DefaultMaxTokens,
	}
}
