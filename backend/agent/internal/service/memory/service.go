// Package memory 封装小说长期记忆的核心领域逻辑：
//   - 三级降级语义检索（pgvector 向量检索 → memory_chunks 关键词匹配 → chapters 兜底匹配）
//   - 章节记忆同步（可选摘要提炼 + 正文自然段切块 + 自动维度绑定 + 向量/纯文本降级落库）
//
// 本包不依赖任何 pb 传输结构，可被 SearchMemory、RunAgent 及后台 MemorySync worker 共同复用。
package memory

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"

	"novelagent/agent/internal/llm"
	"novelagent/agent/internal/memorysync"
	"novelagent/agent/internal/model"
	"novelagent/agent/internal/repo"
	"novelagent/agent/internal/service/llmconfig"
	"novelagent/common/dberr"
)

// searchEmbedTimeout 约束检索阶段外部 Embedding 调用的最长等待时间，
// 确保上游抖动或超时后仍有充足时间降级为关键词查库（30s 总预算内留出 15s 降级空间）。
const searchEmbedTimeout = 15 * time.Second

// Item 表示检索返回的单条长期记忆片段（纯领域模型，不绑定 pb）。
type Item struct {
	ID        int64
	Kind      string
	Content   string
	Score     float32
	ChapterID int64
}

// SearchResult 表示记忆检索结果及向量模型对齐元信息。
type SearchResult struct {
	Items                 []Item
	EmbeddingMismatch     bool
	NovelEmbeddingModel   string
	NovelEmbeddingDim     int32
	CurrentEmbeddingModel string
	CurrentEmbeddingDim   int32
}

// Service 聚合小说长期记忆的检索与章节同步能力。
type Service struct {
	repos  *repo.Repos
	llm    *llm.Client
	llmCfg *llmconfig.Service
}

// New 构造 memory 领域服务实例。
func New(repos *repo.Repos, llmCli *llm.Client, cfgSvc *llmconfig.Service) *Service {
	return &Service{
		repos:  repos,
		llm:    llmCli,
		llmCfg: cfgSvc,
	}
}

// SyncHandler 返回供 memorysync.Syncer 直接绑定的后台任务处理函数。
func (s *Service) SyncHandler() memorysync.Handler {
	return func(ctx context.Context, job memorysync.Job) {
		s.SyncChapter(ctx, job.UserID, job.NovelID, job.ChapterID, job.Opts)
	}
}

// SearchForNovel 供 SearchMemory 与 RunAgent 复用（调用方已完成归属校验，避免重复查库）。
// preloadedCfg 非空时直接复用，避免 RunAgent 重复查询并解密用户 LLM 配置。
func (s *Service) SearchForNovel(
	ctx context.Context,
	userID int64,
	novel *model.Novel,
	preloadedCfg *llm.RuntimeConfig,
	query string,
	topK int,
) (*SearchResult, error) {
	if topK <= 0 {
		topK = 5
	} else if topK > 20 {
		topK = 20
	}

	logger := logx.WithContext(ctx)
	meta := &SearchResult{}

	var cfg llm.RuntimeConfig
	var cfgLoaded bool
	if preloadedCfg != nil {
		cfg = *preloadedCfg
		cfgLoaded = true
	} else if s.llm != nil && s.llmCfg != nil {
		if loaded, err := s.llmCfg.Load(ctx, userID); err == nil {
			cfg = loaded
			cfgLoaded = true
		}
	}

	// 1. 检查本书向量模型/维度与用户当前配置是否对齐
	if s.llm != nil && cfgLoaded {
		switch CheckAlignment(novel, cfg) {
		case AlignMatched:
			embedCtx, cancelEmbed := context.WithTimeout(ctx, searchEmbedTimeout)
			vec, err := s.llm.Embed(embedCtx, cfg, query)
			cancelEmbed()
			if err == nil && len(vec) == cfg.EmbeddingDimension {
				rows, sqlErr := s.repos.Memory.SearchByVector(ctx, novel.ID, vec, topK)
				if sqlErr != nil {
					logger.Errorf("pgvector 记忆检索查询失败（降级为关键词匹配）: %v", sqlErr)
				} else if len(rows) > 0 {
					return rowsToResult(rows), nil
				}
			} else if err != nil {
				logger.Infof("Embedding 检索降级为关键词匹配: %v", err)
			} else {
				logger.Infof("Embedding 检索返回维度与配置不符（降级为关键词匹配）expected=%d actual=%d", cfg.EmbeddingDimension, len(vec))
			}
		case AlignMismatch:
			// 不对齐时禁止执行 pgvector 距离检索（防止维度报错或跨模型脏召回），降级关键词并提示前端
			meta.EmbeddingMismatch = true
			meta.NovelEmbeddingModel = novel.EmbeddingModel
			meta.NovelEmbeddingDim = novel.EmbeddingDim
			meta.CurrentEmbeddingModel = cfg.EmbeddingModel
			meta.CurrentEmbeddingDim = int32(cfg.EmbeddingDimension)
		}
	}

	attachMeta := func(res *SearchResult) *SearchResult {
		res.EmbeddingMismatch = meta.EmbeddingMismatch
		res.NovelEmbeddingModel = meta.NovelEmbeddingModel
		res.NovelEmbeddingDim = meta.NovelEmbeddingDim
		res.CurrentEmbeddingModel = meta.CurrentEmbeddingModel
		res.CurrentEmbeddingDim = meta.CurrentEmbeddingDim
		return res
	}

	// 2. 降级检索：将整句查询拆分为关键词并转义 LIKE 通配符，在 memory_chunks 中做 OR 匹配
	keywords := ExtractSearchKeywords(query)
	if len(keywords) == 0 {
		return attachMeta(&SearchResult{}), nil
	}

	if chunkRows, err := s.repos.Memory.SearchByKeywords(ctx, novel.ID, keywords, topK); err != nil {
		logger.Errorf("memory_chunks 关键词降级检索失败: %v", err)
	} else if len(chunkRows) > 0 {
		return attachMeta(rowsToResult(chunkRows)), nil
	}

	// 3. 兜底检索：直接按关键词匹配该小说的章节标题、细纲、摘要与正文
	chapters, err := s.repos.Chapter.SearchByKeywords(ctx, novel.ID, keywords, topK)
	if err != nil {
		return nil, err
	}

	items := make([]Item, 0, len(chapters))
	for _, ch := range chapters {
		snippet := ch.Summary
		if strings.TrimSpace(snippet) == "" {
			snippet = ch.Outline
		}
		if strings.TrimSpace(snippet) == "" {
			snippet = ch.Content
		}
		items = append(items, Item{
			ID:        ch.ID,
			Kind:      string(repo.MemoryChunkKindSummary),
			Content:   "【" + ch.Title + "】" + TruncateRunes(snippet, 260),
			Score:     0,
			ChapterID: ch.ID,
		})
	}
	return attachMeta(&SearchResult{Items: items}), nil
}

func rowsToResult(rows []repo.MemoryChunkRow) *SearchResult {
	items := make([]Item, 0, len(rows))
	for _, r := range rows {
		items = append(items, Item{
			ID:        r.ID,
			Kind:      r.Kind,
			Content:   r.Content,
			Score:     r.Score,
			ChapterID: r.ChapterID,
		})
	}
	return &SearchResult{Items: items}
}

// SyncChapter 执行单次章节记忆同步（回库拉取最新正文、可选生成摘要、可选正文分块及可选向量化）。
func (s *Service) SyncChapter(ctx context.Context, userID, novelID, chapterID int64, opts memorysync.Options) {
	logger := logx.WithContext(ctx)

	chPtr, chErr := s.repos.Chapter.FindByNovel(ctx, novelID, chapterID)
	if errors.Is(chErr, dberr.ErrNotFound) {
		logger.Infof("章节已删除，跳过记忆同步 (novel_id=%d chapter_id=%d)", novelID, chapterID)
		return
	}
	if chErr != nil {
		logger.Errorf("记忆同步加载章节失败 (novel_id=%d chapter_id=%d): %v", novelID, chapterID, chErr)
		return
	}

	job := &chapterSyncJob{
		svc:   s,
		ctx:   ctx,
		log:   logger,
		ch:    *chPtr,
		align: AlignSkipped,
	}
	job.prepare(userID)

	if opts.SaveSummary {
		job.syncSummary(opts.GenerateSummary)
	}
	if opts.SaveChunks {
		job.syncChunks()
	}
}

// chapterSyncJob 封装单章记忆同步的局部状态（LLM 配置与向量对齐状态），替代散落的闭包与指针传参。
type chapterSyncJob struct {
	svc       *Service
	ctx       context.Context
	log       logx.Logger
	ch        model.Chapter
	llmCfg    llm.RuntimeConfig
	cfgLoaded bool
	align     AlignStatus
}

func (j *chapterSyncJob) prepare(userID int64) {
	if j.svc.llm != nil && j.svc.llmCfg != nil {
		if cfg, err := j.svc.llmCfg.Load(j.ctx, userID); err == nil {
			j.llmCfg = cfg
			j.cfgLoaded = true
		}
	}
	if !j.cfgLoaded {
		return
	}
	novel, err := j.svc.repos.Novel.FindByID(j.ctx, j.ch.NovelID)
	if err != nil {
		j.log.Errorf("查询小说向量绑定失败（降级为纯文本存储）novel_id=%d: %v", j.ch.NovelID, err)
		return
	}
	j.align = CheckAlignment(novel, j.llmCfg)
	if j.align == AlignMismatch {
		j.log.Infof(
			"章节记忆跳过向量写入（模型/维度不对齐）novel_id=%d novel=%s(%d) current=%s(%d)",
			j.ch.NovelID, novel.EmbeddingModel, novel.EmbeddingDim, j.llmCfg.EmbeddingModel, j.llmCfg.EmbeddingDimension,
		)
	}
}

func (j *chapterSyncJob) canEmbed() bool {
	return j.svc.llm != nil && j.cfgLoaded && (j.align == AlignMatched || j.align == AlignUnbound)
}

func (j *chapterSyncJob) ensureBound() bool {
	if j.align == AlignMatched {
		return true
	}
	if j.align != AlignUnbound {
		return false
	}
	bound, err := j.svc.repos.Novel.BindEmbeddingIfEmpty(
		j.ctx, j.ch.NovelID, j.llmCfg.EmbeddingModel, int32(j.llmCfg.EmbeddingDimension),
	)
	if err != nil {
		j.log.Errorf("绑定小说向量模型失败（降级为纯文本）novel_id=%d: %v", j.ch.NovelID, err)
		j.align = AlignSkipped
		return false
	}
	if !bound {
		if latest, lErr := j.svc.repos.Novel.FindByID(j.ctx, j.ch.NovelID); lErr != nil || CheckAlignment(latest, j.llmCfg) != AlignMatched {
			j.align = AlignMismatch
			return false
		}
	}
	j.align = AlignMatched
	return true
}

func (j *chapterSyncJob) syncSummary(generateSummary bool) {
	if generateSummary && j.svc.llm != nil && j.cfgLoaded && j.llmCfg.HasChatConfig() && strings.TrimSpace(j.ch.Content) != "" {
		prompt := fmt.Sprintf(
			"请用 200~300 字提炼以下小说章节的核心剧情摘要，保留关键人物行动、核心冲突、重要道具/设定与伏笔线索，不要输出多余客套：\n\n章节：第 %d 章 %s\n正文：\n%s",
			j.ch.Seq, strings.TrimSpace(j.ch.Title), TruncateRunes(j.ch.Content, 6000),
		)
		summary, err := j.svc.llm.Chat(j.ctx, j.llmCfg, []llm.Message{
			{Role: "system", Content: "你是一位专业的小说剧情记忆整理助手，擅长提炼精炼、准确的章节梗概。"},
			{Role: "user", Content: prompt},
		}, 512)
		if err != nil {
			j.log.Infof("调用对话模型生成章节摘要失败（回退使用现有摘要/正文片段）chapter_id=%d: %v", j.ch.ID, err)
		} else if summary != "" {
			j.ch.Summary = summary
			if upErr := j.svc.repos.Chapter.UpdateSummary(j.ctx, j.ch.ID, summary); upErr != nil {
				j.log.Errorf("回写 chapters.summary 失败 (chapter_id=%d): %v", j.ch.ID, upErr)
			}
		}
	}

	var parts []string
	if t := strings.TrimSpace(j.ch.Title); t != "" {
		parts = append(parts, "章节标题："+t)
	}
	if o := strings.TrimSpace(j.ch.Outline); o != "" {
		parts = append(parts, "细纲："+TruncateRunes(o, 400))
	}
	if s := strings.TrimSpace(j.ch.Summary); s != "" {
		parts = append(parts, "摘要："+TruncateRunes(s, 500))
	} else if c := strings.TrimSpace(j.ch.Content); c != "" {
		parts = append(parts, "正文片段："+TruncateRunes(c, 800))
	}
	if len(parts) == 0 {
		return
	}
	chunkText := strings.Join(parts, "\n")

	var summaryVec []float32
	if j.canEmbed() {
		vec, err := j.svc.llm.Embed(j.ctx, j.llmCfg, chunkText)
		if err != nil {
			j.log.Infof("章节摘要向量化跳过（降级为纯文本存储）: %v", err)
		} else if len(vec) != j.llmCfg.EmbeddingDimension {
			j.log.Infof("章节摘要向量维度与配置不符（降级为纯文本存储）expected=%d actual=%d", j.llmCfg.EmbeddingDimension, len(vec))
		} else if j.ensureBound() {
			summaryVec = vec
		}
	}

	guard := repo.EmbeddingGuard{
		Model: j.llmCfg.EmbeddingModel,
		Dim:   j.llmCfg.EmbeddingDimension,
	}
	if err := j.svc.repos.Memory.ReplaceChapterSummary(j.ctx, j.ch.NovelID, j.ch.ID, chunkText, summaryVec, guard); err != nil {
		j.log.Errorf("同步章节摘要记忆失败 (chapter_id=%d): %v", j.ch.ID, err)
	}
}

func (j *chapterSyncJob) syncChunks() {
	texts := SplitChapterChunks(j.ch.Title, j.ch.Seq, j.ch.Content, DefaultChunkMaxRunes, DefaultChunkOverlapRunes)
	if len(texts) == 0 {
		// 章节正文被清空时显式删除旧正文切片，避免已删除内容继续残留在长期记忆中被召回
		if err := j.svc.repos.Memory.ReplaceChapterChunks(j.ctx, j.ch.NovelID, j.ch.ID, nil, repo.EmbeddingGuard{}); err != nil {
			j.log.Errorf("清理空章节正文分块记忆失败 (chapter_id=%d): %v", j.ch.ID, err)
		}
		return
	}

	inputs := make([]repo.MemoryChunkInput, len(texts))
	for i, text := range texts {
		inputs[i] = repo.MemoryChunkInput{Content: text}
	}

	if j.canEmbed() {
		vecs, err := j.svc.llm.EmbedBatch(j.ctx, j.llmCfg, texts)
		if err != nil {
			j.log.Infof("正文分块批量向量化跳过（降级为纯文本存储）chapter_id=%d: %v", j.ch.ID, err)
		} else {
			allMatchDim := len(vecs) == len(texts)
			actualDim := 0
			for _, v := range vecs {
				if len(v) != j.llmCfg.EmbeddingDimension {
					allMatchDim = false
					actualDim = len(v)
					break
				}
			}
			if !allMatchDim {
				j.log.Infof("正文分块向量维度与配置不符（降级为纯文本存储）chapter_id=%d expected=%d actual=%d", j.ch.ID, j.llmCfg.EmbeddingDimension, actualDim)
			} else if j.ensureBound() {
				for i, v := range vecs {
					inputs[i].Embedding = v
				}
			}
		}
	}

	guard := repo.EmbeddingGuard{
		Model: j.llmCfg.EmbeddingModel,
		Dim:   j.llmCfg.EmbeddingDimension,
	}
	if err := j.svc.repos.Memory.ReplaceChapterChunks(j.ctx, j.ch.NovelID, j.ch.ID, inputs, guard); err != nil {
		j.log.Errorf("同步正文分块记忆失败 (chapter_id=%d): %v", j.ch.ID, err)
	}
}
