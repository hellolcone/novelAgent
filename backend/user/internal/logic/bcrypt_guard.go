package logic

import (
	"context"
	"runtime"
	"time"

	"golang.org/x/crypto/bcrypt"

	"novelagent/common/errx"
	"novelagent/common/strx"
)

const (
	// 密码与账号字段统一约束（与 bcrypt 算法上限及 user_schema.sql VARCHAR(N) 对齐）
	minPasswordBytes = 8
	maxPasswordBytes = 72 // bcrypt 最多读取前 72 字节，超长会被 CompareHashAndPassword 静默截断
	maxEmailRunes    = 255
	maxUsernameRunes = 64
	maxClientIPRunes = 45 // 与 user_schema.sql users.last_login_ip VARCHAR(45) 对齐

	// bcryptQueueWaitTimeout 排队等待 bcrypt 算力槽位的最大时长；超时快速失败以防止高并发排队雪崩。
	bcryptQueueWaitTimeout = 2 * time.Second
)

// sanitizeClientIP 清洗并截断入库客户端 IP（去控制字符/NUL 并限长 45 字符），防止异常 metadata 触发 PG 500。
func sanitizeClientIP(raw string) string {
	return strx.CleanSingleLine(raw, maxClientIPRunes)
}

// bcryptSem 限制进程内同时执行高 CPU 开销 bcrypt 运算的最大协程数（max(1, GOMAXPROCS-1)），
// 预留至少 1 个逻辑核给 ValidateToken / GetUser 等高频轻量 RPC，实现舱壁隔离。
var bcryptSem = make(chan struct{}, max(1, runtime.GOMAXPROCS(0)-1))

// runWithBcryptLimit 在带缓冲 channel 信号量保护下执行 bcrypt 计算，支持 context 取消与排队超时快速失败。
func runWithBcryptLimit(ctx context.Context, sem chan struct{}, waitTimeout time.Duration, fn func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	timer := time.NewTimer(waitTimeout)
	defer timer.Stop()

	select {
	case sem <- struct{}{}:
		defer func() { <-sem }()
		if err := ctx.Err(); err != nil {
			return err
		}
		return fn()
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return errx.ErrAuthBusy
	}
}

// comparePasswordWithLimit 在并发信号量保护下执行 bcrypt 验密（供登录与未知邮箱等时比对共用）：
//   - matched=true, err=nil：密码匹配；
//   - matched=false, err=nil：密码不匹配（正常业务失败，计入错误次数）；
//   - matched=false, err!=nil：等待算力超时（ErrAuthBusy）或请求已取消（不误记为密码错误）。
func comparePasswordWithLimit(ctx context.Context, hashedPassword, password []byte) (bool, error) {
	// 底层兜底拦截 >72 字节输入，防止任何调用方触发 bcrypt 静默截断绕过
	if len(password) > maxPasswordBytes {
		return false, nil
	}
	var matched bool
	err := runWithBcryptLimit(ctx, bcryptSem, bcryptQueueWaitTimeout, func() error {
		if bcrypt.CompareHashAndPassword(hashedPassword, password) == nil {
			matched = true
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return matched, nil
}

// generatePasswordHashWithLimit 在并发信号量保护下生成 bcrypt 密码哈希（供注册流程复用）。
func generatePasswordHashWithLimit(ctx context.Context, password []byte) ([]byte, error) {
	var hash []byte
	err := runWithBcryptLimit(ctx, bcryptSem, bcryptQueueWaitTimeout, func() error {
		var genErr error
		hash, genErr = bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)
		return genErr
	})
	if err != nil {
		return nil, err
	}
	return hash, nil
}
