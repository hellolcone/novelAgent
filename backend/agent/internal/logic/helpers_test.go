package logic

import (
	"strings"
	"testing"
	"time"

	"novelagent/agent/internal/model"
	"novelagent/agent/internal/repo"
	"novelagent/agent/internal/service/memory"
)

func TestIsValidTextChineseRunes(t *testing.T) {
	// 100 个汉字 = 300 字节，按字符数应通过 <= 200 的校验
	cn100 := strings.Repeat("剑", 100)
	if !isValidText(cn100, 200) {
		t.Fatal("expected 100 Chinese characters to pass maxRunes=200")
	}
	if isValidText("", 200) {
		t.Fatal("expected empty string to fail isValidText")
	}
	cn201 := strings.Repeat("剑", 201)
	if isValidText(cn201, 200) {
		t.Fatal("expected 201 Chinese characters to fail maxRunes=200")
	}
}

func TestCountWordsAndTruncateRunes(t *testing.T) {
	if got := countWords("第 一 章\n剑起青云\t！"); got != 8 {
		t.Fatalf("countWords got %d, want 8", got)
	}
	if got := memory.TruncateRunes("青云山断剑重铸", 3); got != "青云山..." {
		t.Fatalf("TruncateRunes got %q, want %q", got, "青云山...")
	}
}

func TestEscapeLikeAndExtractKeywords(t *testing.T) {
	if got := repo.EscapeLike(`100%_test\ok`); got != `100\%\_test\\ok` {
		t.Fatalf("repo.EscapeLike got %q", got)
	}

	kws := memory.ExtractSearchKeywords("写主角重回青云山，找回断剑、揭开师父失踪之谜！")
	if len(kws) < 3 {
		t.Fatalf("expected >= 3 keywords, got %v", kws)
	}
}

func TestDedupFingerprint(t *testing.T) {
	a := dedupFingerprint("ab", "c")
	b := dedupFingerprint("a", "bc")
	if a == b {
		t.Fatalf("expected distinct fingerprints for different part boundaries, both got %q", a)
	}
	if len(a) != 16 {
		t.Fatalf("expected 16-char hex fingerprint, got len=%d (%q)", len(a), a)
	}
	if a != dedupFingerprint("ab", "c") {
		t.Fatal("expected deterministic fingerprint")
	}
}

func TestDeltaBatcher(t *testing.T) {
	var sent []string
	b := newDeltaBatcher(50*time.Millisecond, 12, func(s string) error {
		sent = append(sent, s)
		return nil
	})

	// 首个 delta 立即发送，保障首字零延迟
	if err := b.Push("林"); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0] != "林" {
		t.Fatalf("expected first delta flushed immediately, got %v", sent)
	}

	// 后续短 delta 合并缓冲，达到 maxBytes(12) 时触发一次发送
	for _, tok := range []string{"玄", "拔", "出", "断", "剑"} {
		if err := b.Push(tok); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.Flush(); err != nil {
		t.Fatal(err)
	}

	if got := strings.Join(sent, ""); got != "林玄拔出断剑" {
		t.Fatalf("joined text mismatch: got %q", got)
	}
	if len(sent) >= 6 {
		t.Fatalf("expected deltas to be coalesced, got %d sends: %v", len(sent), sent)
	}
}

func TestTailRunesAndEntitiesContext(t *testing.T) {
	tail, trunc := tailRunes("你好世界", 10)
	if trunc || tail != "你好世界" {
		t.Fatalf("short string should not truncate: tail=%q trunc=%v", tail, trunc)
	}
	tail, trunc = tailRunes("一二三四五六七", 3)
	if !trunc || tail != "五六七" {
		t.Fatalf("expected tail 五六七, got tail=%q trunc=%v", tail, trunc)
	}

	got := formatEntitiesContext([]*model.MemoryEntity{
		{Type: "foreshadow", Name: "玉简之谜", DataJSON: `{"status":"未回收"}`},
		{Type: "relation", Name: "师徒反目", DataJSON: "{}"},
	}, 20)
	if !strings.Contains(got, "[伏笔] 玉简之谜") || !strings.Contains(got, "[人物关系] 师徒反目") {
		t.Fatalf("unexpected entities context: %s", got)
	}

	// 单角色 Supervisor 模式不注入多余的「后续角色」提示
	msgs := buildStepMessages(agentModeSupervisor, 0, 1, model.PipelineNode{Key: "writer", SystemPrompt: "base"}, "ctx", "inst", nil)
	if strings.Contains(msgs[0].Content, "主控调度提示") {
		t.Fatalf("single-step supervisor should not inject handoff prompt: %s", msgs[0].Content)
	}
	msgsMulti := buildStepMessages(agentModeSupervisor, 0, 2, model.PipelineNode{Key: "planner", SystemPrompt: "base"}, "ctx", "inst", nil)
	if !strings.Contains(msgsMulti[0].Content, "主控调度提示") {
		t.Fatalf("multi-step supervisor first step should inject handoff prompt: %s", msgsMulti[0].Content)
	}
}
