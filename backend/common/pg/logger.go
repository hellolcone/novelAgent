package pg

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/zeromicro/go-zero/core/logx"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// maxLoggedSQLBytes 单条 GORM 日志最多输出的 SQL 字节数，防止批量写入模板撑爆日志。
const maxLoggedSQLBytes = 1024

// logxLogger 将 GORM 的慢 SQL 与错误日志桥接到 go-zero 的 logx，自动携带 ctx 中的 trace_id / span_id。
type logxLogger struct {
	level                     logger.LogLevel
	slowThreshold             time.Duration
	ignoreRecordNotFoundError bool
}

func newLogxLogger(slowThreshold time.Duration) logger.Interface {
	return &logxLogger{
		level:                     logger.Warn,
		slowThreshold:             slowThreshold,
		ignoreRecordNotFoundError: true,
	}
}

func (l *logxLogger) LogMode(level logger.LogLevel) logger.Interface {
	cp := *l
	cp.level = level
	return &cp
}

func (l *logxLogger) Info(ctx context.Context, msg string, data ...any) {
	if l.level >= logger.Info {
		logx.WithContext(ctx).Infof(msg, data...)
	}
}

func (l *logxLogger) Warn(ctx context.Context, msg string, data ...any) {
	if l.level >= logger.Warn {
		// go-zero logx 无独立 Warn 级别；此处走 Infof 并带 [gorm warn] 前缀，避免把非慢查询告警误写入 slow.log
		logx.WithContext(ctx).Infof("[gorm warn] "+msg, data...)
	}
}

func (l *logxLogger) Error(ctx context.Context, msg string, data ...any) {
	if l.level >= logger.Error {
		logx.WithContext(ctx).Errorf(msg, data...)
	}
}

func (l *logxLogger) Trace(ctx context.Context, begin time.Time, fc func() (sql string, rowsAffected int64), err error) {
	if l.level <= logger.Silent {
		return
	}
	elapsed := time.Since(begin)
	switch {
	case err != nil && l.level >= logger.Error && (!errors.Is(err, gorm.ErrRecordNotFound) || !l.ignoreRecordNotFoundError):
		sql, rows := fc()
		logx.WithContext(ctx).Errorf("gorm sql error [%s] [rows:%d] %s | err=%v", elapsed, rows, truncateSQL(sql), err)
	case l.slowThreshold != 0 && elapsed > l.slowThreshold && l.level >= logger.Warn:
		sql, rows := fc()
		logx.WithContext(ctx).Slowf("gorm slow sql [%s > %s] [rows:%d] %s", elapsed, l.slowThreshold, rows, truncateSQL(sql))
	case l.level == logger.Info:
		sql, rows := fc()
		logx.WithContext(ctx).Infof("gorm sql [%s] [rows:%d] %s", elapsed, rows, truncateSQL(sql))
	}
}

// ParamsFilter 实现 gorm.ParamsFilter 接口：返回 nil 参数，使日志仅输出带 $1 占位符的 SQL 模板，
// 防止邮箱、密码哈希、API Key 密文或长篇正文等绑定参数落盘。
func (l *logxLogger) ParamsFilter(_ context.Context, sql string, _ ...any) (string, []any) {
	return sql, nil
}

// truncateSQL 按 UTF-8 字符边界将超长 SQL 截断至 maxLoggedSQLBytes 以内。
func truncateSQL(sql string) string {
	if len(sql) <= maxLoggedSQLBytes {
		return sql
	}
	cut := maxLoggedSQLBytes
	for cut > 0 && !utf8.RuneStart(sql[cut]) {
		cut--
	}
	return fmt.Sprintf("%s...(len=%d)", sql[:cut], len(sql))
}
