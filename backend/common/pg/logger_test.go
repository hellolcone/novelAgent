package pg

import (
	"context"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
)

func TestLogxLogger_ParamsFilterStripsBoundParams(t *testing.T) {
	l := newLogxLogger(200 * time.Millisecond)
	pf, ok := l.(gorm.ParamsFilter)
	if !ok {
		t.Fatal("logxLogger 未实现 gorm.ParamsFilter 接口")
	}

	sql, params := pf.ParamsFilter(context.Background(), "SELECT * FROM users WHERE email = $1", "secret@example.com")
	if sql != "SELECT * FROM users WHERE email = $1" {
		t.Fatalf("SQL 模板不应被修改，实际: %s", sql)
	}
	if params != nil {
		t.Fatalf("期望绑定参数被清空为 nil，实际: %#v", params)
	}
}

func TestTruncateSQL_UTF8Safe(t *testing.T) {
	short := "SELECT id FROM chapters WHERE id = $1"
	if got := truncateSQL(short); got != short {
		t.Fatalf("短 SQL 不应被截断，实际: %s", got)
	}

	long := "SELECT * FROM chapters WHERE title = '" + strings.Repeat("夜色", 400) + "'"
	got := truncateSQL(long)
	if !strings.Contains(got, "...(len=") {
		t.Fatalf("期望超长 SQL 包含截断标记，实际: %s", got)
	}
	if !utf8.ValidString(got) {
		t.Fatalf("截断后破坏了 UTF-8 编码: %q", got)
	}
}
