package memory

import (
	"fmt"
	"strings"
)

const (
	DefaultChunkMaxRunes     = 700
	DefaultChunkOverlapRunes = 100
)

// SplitChapterChunks 将章节正文按自然段切分为多个带上下文重叠的记忆块，
// 供 memory_chunks (kind='chunk') 存储与精准召回。
func SplitChapterChunks(title string, seq int32, content string, maxRunes, overlapRunes int) []string {
	cleaned := strings.TrimSpace(content)
	if cleaned == "" {
		return nil
	}
	if maxRunes <= 0 {
		maxRunes = DefaultChunkMaxRunes
	}
	if overlapRunes < 0 || overlapRunes >= maxRunes {
		overlapRunes = min(DefaultChunkOverlapRunes, maxRunes/5)
	}

	var prefix string
	t := strings.TrimSpace(title)
	if seq > 0 && t != "" {
		prefix = fmt.Sprintf("【第 %d 章 %s】\n", seq, t)
	} else if t != "" {
		prefix = fmt.Sprintf("【%s】\n", t)
	}

	// 按自然段拆分并过滤空行
	rawParas := strings.Split(strings.ReplaceAll(cleaned, "\r\n", "\n"), "\n")
	paras := make([]string, 0, len(rawParas))
	for _, p := range rawParas {
		p = strings.TrimSpace(p)
		if p != "" {
			paras = append(paras, p)
		}
	}
	if len(paras) == 0 {
		return nil
	}

	type chunkUnit struct {
		text       string
		runes      int
		fromWindow bool // 标记该单元由超长段滑窗切分产出（自身已含重叠，合并时不再重复叠加 tail）
	}

	// 对超长单段先行按 maxRunes/overlapRunes 滑动切分，避免单块撑爆
	units := make([]chunkUnit, 0, len(paras))
	for _, p := range paras {
		rs := []rune(p)
		if len(rs) <= maxRunes {
			units = append(units, chunkUnit{text: p, runes: len(rs)})
			continue
		}
		step := maxRunes - overlapRunes
		if step <= 0 {
			step = maxRunes
		}
		for start := 0; start < len(rs); start += step {
			end := start + maxRunes
			if end > len(rs) {
				end = len(rs)
			}
			units = append(units, chunkUnit{
				text:       string(rs[start:end]),
				runes:      end - start,
				fromWindow: start > 0,
			})
			if end == len(rs) {
				break
			}
		}
	}

	// 将段落合并为不超过 maxRunes 的块，并在相邻块之间保留尾部 overlapRunes 重叠
	var chunks []string
	var cur []string
	curRunes := 0
	hasNewContent := false

	flush := func() {
		if len(cur) == 0 || !hasNewContent {
			return
		}
		body := strings.Join(cur, "\n")
		chunks = append(chunks, prefix+body)
		hasNewContent = false

		// 保留尾部约 overlapRunes 作为下一块的重叠上下文
		if overlapRunes > 0 {
			rs := []rune(body)
			if len(rs) > overlapRunes {
				tail := strings.TrimSpace(string(rs[len(rs)-overlapRunes:]))
				if tail != "" {
					cur = []string{tail}
					curRunes = len([]rune(tail))
					return
				}
			}
		}
		cur = nil
		curRunes = 0
	}

	for _, u := range units {
		// 滑窗切分出的后续单元自带重叠，直接清掉上块 tail 避免双重重叠；
		// 否则若加上当前单元会超出 maxRunes，先 flush；若 flush 后连同 tail 仍超 maxRunes，放弃 tail 保上限。
		if u.fromWindow {
			if hasNewContent {
				flush()
			}
			cur = nil
			curRunes = 0
		} else if curRunes > 0 && curRunes+1+u.runes > maxRunes {
			if hasNewContent {
				flush()
			}
			if curRunes > 0 && curRunes+1+u.runes > maxRunes {
				cur = nil
				curRunes = 0
			}
		}

		cur = append(cur, u.text)
		hasNewContent = true
		if curRunes > 0 {
			curRunes += 1 + u.runes
		} else {
			curRunes = u.runes
		}
	}
	if hasNewContent && len(cur) > 0 {
		chunks = append(chunks, prefix+strings.Join(cur, "\n"))
	}
	return chunks
}
