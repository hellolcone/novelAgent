package logic

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/zeromicro/go-zero/core/mr"

	"novelagent/agent/internal/llm"
	"novelagent/agent/internal/model"
	"novelagent/agent/internal/service/memory"
)

const (
	// 前序协作角色产出拼接上限，防止多角色接力后 prompt 撑爆上下文窗口：
	// 紧邻上一步（如 writer -> editor/critic）给予更大预算以完整保留整章初稿，更早步骤（如 planner 细纲）按 3000 字限长
	maxLastStepRunes       = 8000
	maxHistoryPerStepRunes = 3000
	maxHistoryTotalRunes   = 12000

	// 小说上下文拼装截断与条数上限（平衡设定完整度与 Prompt Token 消耗）
	ctxMaxSynopsisRunes       = 500
	ctxMaxWorldSettingRunes   = 1000
	ctxMaxStyleGuideRunes     = 500
	ctxMaxCharacters          = 15
	ctxMaxCharacterProfile    = 200
	ctxMaxCharacterStyle      = 100
	ctxMaxChapterOutlineRunes = 600
	ctxMaxChapterTailRunes    = 1500
	ctxMemoryQueryRunes       = 200
	ctxMemoryRecallTopK       = 3
	ctxMaxMemoryItemRunes     = 300
	ctxMaxEntities            = 20
	ctxMaxEntityDataRunes     = 200
	ctxMaxCharacterStateRunes = 150
)

// stepOutput 记录前置协作角色的产出，供后续角色接力参考。
type stepOutput struct {
	roleName string
	roleKey  string
	content  string
}

// buildStepMessages 拼装单步协作角色的 System Prompt 与 User Prompt（含按预算截断的前置产出）。
func buildStepMessages(mode string, stepIdx, totalSteps int, role model.PipelineNode, novelContext, instruction string, history []stepOutput) []llm.Message {
	systemPrompt := role.SystemPrompt
	if mode == agentModeSupervisor && stepIdx == 0 && totalSteps > 1 {
		systemPrompt += "\n\n【主控调度提示】当前处于 Supervisor 模式，请先明确拆解本次写作任务的核心目标、关键约束与后续角色需要注意的要点。"
	}

	var userPrompt strings.Builder
	userPrompt.WriteString(novelContext)
	userPrompt.WriteString("\n【用户指令】\n")
	userPrompt.WriteString(instruction)
	userPrompt.WriteString("\n")
	if histText := buildHistoryPrompt(history); histText != "" {
		userPrompt.WriteString(histText)
	}

	return []llm.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt.String()},
	}
}

// buildHistoryPrompt 倒序分配字符预算拼装前置协作角色产出：
// 紧邻上一步优先按 maxLastStepRunes 完整保留，更早步骤按 maxHistoryPerStepRunes 限长。
func buildHistoryPrompt(history []stepOutput) string {
	if len(history) == 0 {
		return ""
	}
	snippets := make([]string, len(history))
	remaining := maxHistoryTotalRunes
	for idx := len(history) - 1; idx >= 0 && remaining > 0; idx-- {
		budget := maxHistoryPerStepRunes
		if idx == len(history)-1 {
			budget = maxLastStepRunes
		}
		if budget > remaining {
			budget = remaining
		}
		snippets[idx] = memory.TruncateRunes(history[idx].content, budget)
		remaining -= utf8.RuneCountInString(snippets[idx])
	}

	var b strings.Builder
	b.WriteString("\n【前置协作角色产出（请在此基础上继续推进或审校）】\n")
	for idx, h := range history {
		if snippets[idx] == "" {
			continue
		}
		fmt.Fprintf(&b, "\n--- %s（%s）---\n%s\n", h.roleName, h.roleKey, snippets[idx])
	}
	return b.String()
}

// buildNovelContext 汇总小说世界观、文风、人物设定、当前章节以及召回的相关记忆。
func (l *RunAgentLogic) buildNovelContext(ctx context.Context, novel *model.Novel, userID, chapterID int64, llmCfg llm.RuntimeConfig, instruction string) string {
	var b strings.Builder
	b.WriteString("【小说基础设定】\n")
	fmt.Fprintf(&b, "书名：%s\n", novel.Title)
	if novel.Genre != "" {
		fmt.Fprintf(&b, "题材：%s\n", novel.Genre)
	}
	if novel.Synopsis != "" {
		fmt.Fprintf(&b, "简介：%s\n", memory.TruncateRunes(novel.Synopsis, ctxMaxSynopsisRunes))
	}
	if novel.WorldSetting != "" {
		fmt.Fprintf(&b, "世界观设定：%s\n", memory.TruncateRunes(novel.WorldSetting, ctxMaxWorldSettingRunes))
	}
	if novel.StyleGuide != "" {
		fmt.Fprintf(&b, "文风指南：%s\n", memory.TruncateRunes(novel.StyleGuide, ctxMaxStyleGuideRunes))
	}

	// 并发加载人物卡、结构化记忆实体、当前章节与长期记忆召回（四步彼此独立、单步失败自动降级），降低首包延迟
	var (
		chars          []*model.Character
		entities       []*model.MemoryEntity
		currentChapter *model.Chapter
		memRes         *memory.SearchResult
	)
	mr.FinishVoid(
		func() {
			rows, err := l.svcCtx.Repo.Character.ListByNovel(ctx, novel.ID, ctxMaxCharacters)
			if err != nil {
				l.Errorf("buildNovelContext 加载人物卡失败 (novel_id=%d): %v", novel.ID, err)
				return
			}
			chars = rows
		},
		func() {
			rows, err := l.svcCtx.Repo.Entity.ListByNovel(ctx, novel.ID, "", ctxMaxEntities)
			if err != nil {
				l.Errorf("buildNovelContext 加载结构化记忆实体失败 (novel_id=%d): %v", novel.ID, err)
				return
			}
			entities = rows
		},
		func() {
			if chapterID <= 0 {
				return
			}
			ch, err := l.svcCtx.Repo.Chapter.FindContextByNovel(ctx, novel.ID, chapterID, ctxMaxChapterTailRunes)
			if err != nil {
				l.Errorf("buildNovelContext 加载当前章节失败 (chapter_id=%d): %v", chapterID, err)
				return
			}
			currentChapter = ch
		},
		func() {
			resp, err := l.svcCtx.Memory.SearchForNovel(ctx, userID, novel, &llmCfg, memory.TruncateRunes(instruction, ctxMemoryQueryRunes), ctxMemoryRecallTopK)
			if err != nil {
				l.Errorf("buildNovelContext 召回长期记忆失败 (novel_id=%d): %v", novel.ID, err)
				return
			}
			memRes = resp
		},
	)

	// 按固定顺序拼装主要人物设定（含非空动态状态 state_json）
	if len(chars) > 0 {
		b.WriteString("\n【主要人物设定】\n")
		for _, c := range chars {
			fmt.Fprintf(&b, "- %s：%s", c.Name, memory.TruncateRunes(c.Profile, ctxMaxCharacterProfile))
			if c.SpeakingStyle != "" {
				fmt.Fprintf(&b, "（说话风格：%s）", memory.TruncateRunes(c.SpeakingStyle, ctxMaxCharacterStyle))
			}
			if st := strings.TrimSpace(c.StateJSON); st != "" && st != "{}" {
				fmt.Fprintf(&b, "（当前状态：%s）", memory.TruncateRunes(st, ctxMaxCharacterStateRunes))
			}
			b.WriteString("\n")
		}
	}

	// 拼装结构化记忆实体（伏笔、人物状态、人物关系、时间线）
	if entBlock := formatEntitiesContext(entities, ctxMaxEntities); entBlock != "" {
		b.WriteString(entBlock)
	}

	// 拼装当前正在编辑的章节上下文
	if currentChapter != nil {
		fmt.Fprintf(&b, "\n【当前章节：第 %d 章 %s】\n", currentChapter.Seq, currentChapter.Title)
		if currentChapter.Outline != "" {
			fmt.Fprintf(&b, "章节细纲：%s\n", memory.TruncateRunes(currentChapter.Outline, ctxMaxChapterOutlineRunes))
		}
		if currentChapter.Content != "" {
			// O(ctxMaxChapterTailRunes) 零 []rune 分配截取末尾节选，便于续写衔接
			tail, truncated := tailRunes(currentChapter.Content, ctxMaxChapterTailRunes)
			if truncated {
				b.WriteString("当前正文（末尾节选）：\n")
			} else {
				b.WriteString("当前正文：\n")
			}
			b.WriteString(tail)
			b.WriteByte('\n')
		}
	}

	// 拼装召回的相关长期记忆片段
	if memRes != nil && len(memRes.Items) > 0 {
		b.WriteString("\n【相关长期记忆参考】\n")
		for _, item := range memRes.Items {
			fmt.Fprintf(&b, "- %s\n", memory.TruncateRunes(item.Content, ctxMaxMemoryItemRunes))
		}
	}

	return b.String()
}

func formatEntitiesContext(entities []*model.MemoryEntity, limit int) string {
	if len(entities) == 0 || limit <= 0 {
		return ""
	}
	typeLabel := func(t string) string {
		switch t {
		case "character_state":
			return "人物状态"
		case "relation":
			return "人物关系"
		case "foreshadow":
			return "伏笔"
		case "timeline":
			return "时间线"
		default:
			return t
		}
	}
	var b strings.Builder
	b.WriteString("\n【结构化记忆实体（伏笔/关系/状态/时间线）】\n")
	count := 0
	for _, e := range entities {
		if e == nil || count >= limit {
			break
		}
		data := strings.TrimSpace(e.DataJSON)
		if data == "" || data == "{}" {
			fmt.Fprintf(&b, "- [%s] %s\n", typeLabel(e.Type), e.Name)
		} else {
			fmt.Fprintf(&b, "- [%s] %s：%s\n", typeLabel(e.Type), e.Name, memory.TruncateRunes(data, ctxMaxEntityDataRunes))
		}
		count++
	}
	if count == 0 {
		return ""
	}
	return b.String()
}
