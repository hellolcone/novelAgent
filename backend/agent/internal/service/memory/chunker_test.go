package memory

import (
	"strings"
	"testing"
)

func TestSplitChapterChunks(t *testing.T) {
	if got := SplitChapterChunks("序幕", 1, "   \n  ", 700, 100); len(got) != 0 {
		t.Fatalf("empty content should produce 0 chunks, got %d", len(got))
	}

	short := "第一段正文。\n第二段正文。"
	gotShort := SplitChapterChunks("序幕", 1, short, 700, 100)
	if len(gotShort) != 1 {
		t.Fatalf("short content should produce 1 chunk, got %d", len(gotShort))
	}
	if !strings.HasPrefix(gotShort[0], "【第 1 章 序幕】\n") {
		t.Fatalf("expected chapter prefix, got %q", gotShort[0])
	}

	// 构造 3000 字多段长正文，验证分块覆盖末尾情节且存在重叠
	var b strings.Builder
	for i := 0; i < 15; i++ {
		b.WriteString(strings.Repeat("甲", 180))
		b.WriteString("\n")
	}
	b.WriteString("末尾关键伏笔：玉简背面刻着四个古字。")

	chunks := SplitChapterChunks("黑市奇遇", 12, b.String(), 700, 100)
	if len(chunks) < 4 {
		t.Fatalf("expected >= 4 chunks for ~2700 runes, got %d", len(chunks))
	}
	if !strings.Contains(chunks[len(chunks)-1], "玉简背面刻着四个古字") {
		t.Fatalf("last chunk should contain ending foreshadow: %q", chunks[len(chunks)-1])
	}
}

func TestSplitChapterChunks_BoundsAndNoDoubleOverlap(t *testing.T) {
	// 1. 超长单段（1600 字）：每块正文长度严格 <= maxRunes，且不出现双重重叠
	longPara := strings.Repeat("剑", 600) + strings.Repeat("霜", 100) + strings.Repeat("雪", 900)
	chunks := SplitChapterChunks("", 0, longPara, 700, 100)
	if len(chunks) < 3 {
		t.Fatalf("expected >= 3 chunks, got %d", len(chunks))
	}
	for i, c := range chunks {
		if n := len([]rune(c)); n > 700 {
			t.Fatalf("chunk[%d] exceeded maxRunes=700: got %d", i, n)
		}
	}
	// 第二块不应连续出现两段 100 个“霜”
	if strings.Count(chunks[1], strings.Repeat("霜", 100)) > 1 {
		t.Fatalf("detected double overlap in chunk[1]: %q", chunks[1])
	}

	// 2. 小 maxRunes (50) + 超大 overlapRunes (100)：自动钳制不失效
	smallChunks := SplitChapterChunks("", 0, strings.Repeat("云", 180), 50, 100)
	if len(smallChunks) < 4 {
		t.Fatalf("expected >= 4 small chunks, got %d", len(smallChunks))
	}
	for i, c := range smallChunks {
		if n := len([]rune(c)); n > 50 {
			t.Fatalf("small chunk[%d] exceeded maxRunes=50: got %d", i, n)
		}
	}

	// 3. 末尾段文字巧合与前一块结尾相同，不应被误删
	repeated := strings.Repeat("甲", 60) + "重复尾句\n重复尾句"
	repChunks := SplitChapterChunks("", 0, repeated, 64, 10)
	if len(repChunks) != 2 || !strings.HasSuffix(repChunks[1], "重复尾句") {
		t.Fatalf("expected trailing repeated paragraph preserved, got %q", repChunks)
	}
}

func TestExtractSearchKeywords_FallbackHasNoEllipsis(t *testing.T) {
	// 全是单字符（被 <2 过滤）但总长 > 12 的输入触发兜底分支，不应拼 "..."
	kws := ExtractSearchKeywords("a b c d e f g h i j k l m n o p")
	if len(kws) == 0 {
		t.Fatal("expected fallback keyword")
	}
	if strings.Contains(kws[0], "...") {
		t.Fatalf("fallback keyword should not contain ellipsis: %q", kws[0])
	}
}
