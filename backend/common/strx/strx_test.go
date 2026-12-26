package strx

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTruncateRunes_UTF8Safe(t *testing.T) {
	cn := strings.Repeat("小说创作", 30) // 120 个中文字符
	got := TruncateRunes(cn, 64)
	if !utf8.ValidString(got) {
		t.Fatal("truncated string must remain valid UTF-8")
	}
	if n := utf8.RuneCountInString(got); n != 64 {
		t.Fatalf("expected 64 runes, got %d", n)
	}
	if TruncateRunes("web-browser", 64) != "web-browser" {
		t.Fatal("short ASCII string should be returned unchanged")
	}
}

func TestCleanSingleLine_DeviceSanitization(t *testing.T) {
	dirty := "  MacBook\nPro\t(Chrome\x00) " + strings.Repeat("设备", 50)
	got := CleanSingleLine(dirty, 64)
	if !utf8.ValidString(got) {
		t.Fatal("cleaned string must be valid UTF-8")
	}
	if strings.ContainsAny(got, "\n\r\t\x00") {
		t.Fatalf("control characters must be stripped, got %q", got)
	}
	if n := utf8.RuneCountInString(got); n != 64 {
		t.Fatalf("expected capped at 64 runes, got %d", n)
	}
}

func TestWithinRunesAndValidText(t *testing.T) {
	s10 := strings.Repeat("章", 10)
	if !ValidText(s10, 10) || ValidText(s10, 9) || ValidText("", 10) {
		t.Fatal("ValidText boundary check failed")
	}
	if !WithinRunes("", 10) || !WithinRunes(s10, 10) || WithinRunes(s10, 9) {
		t.Fatal("WithinRunes boundary check failed")
	}
	if WithinRunes("alice\x00bob", 64) || ValidText("alice\x00bob", 64) {
		t.Fatal("strings containing NUL byte must be rejected to prevent PostgreSQL UTF-8 500 error")
	}
}
