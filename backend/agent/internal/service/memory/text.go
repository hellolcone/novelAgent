package memory

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// TruncateRunes 按 Unicode 字符数截断字符串，避免截断中文多字节字符；
// 未超限时零 []rune 切片分配直接返回原串。
func TruncateRunes(s string, maxRunes int) string {
	trimmed := strings.TrimSpace(s)
	if maxRunes <= 0 {
		return ""
	}
	if utf8.RuneCountInString(trimmed) <= maxRunes {
		return trimmed
	}
	count := 0
	for i := range trimmed {
		if count == maxRunes {
			return trimmed[:i] + "..."
		}
		count++
	}
	return trimmed
}

// ExtractSearchKeywords 将用户输入或写作指令按空白与中英文标点拆分为最多 6 个检索词；
// 若输入是一整段无标点长中文句，则截取前后核心片段提升命中率。
func ExtractSearchKeywords(query string) []string {
	parts := strings.FieldsFunc(strings.TrimSpace(query), func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r)
	})
	seen := make(map[string]struct{}, len(parts))
	out := make([]string, 0, 6)

	addToken := func(tok string) {
		tok = strings.TrimSpace(tok)
		if tok == "" || len(out) >= 6 {
			return
		}
		if _, ok := seen[tok]; ok {
			return
		}
		seen[tok] = struct{}{}
		out = append(out, tok)
	}

	for _, p := range parts {
		n := utf8.RuneCountInString(p)
		if n < 2 {
			continue
		}
		if n <= 12 {
			addToken(p)
			continue
		}
		// 长无标点片段：切取前 6 字与后 6 字作为关键词，避免整句匹配不到
		rs := []rune(p)
		addToken(string(rs[:6]))
		addToken(string(rs[len(rs)-6:]))
	}

	if len(out) == 0 {
		if trimmed := strings.TrimSpace(query); trimmed != "" {
			// 兜底关键词不能拼 "..."，否则 SQL ILIKE '%...%' 永远无法命中正文
			rs := []rune(trimmed)
			if len(rs) > 12 {
				rs = rs[:12]
			}
			addToken(string(rs))
		}
	}
	return out
}
