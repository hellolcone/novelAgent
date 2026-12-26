// Package strx 提供统一的零分配/早退 Unicode 字符（rune）截断、单行元数据清洗与长度上限校验工具。
//
// 设计原则：
//  1. 附属元数据/审计标签（如登录 Device、默认生成昵称前缀）使用 CleanSingleLine / TruncateRunes 安全截断，不拆分多字节中文 UTF-8；
//  2. 用户业务正文/配置/密钥使用 ValidText / WithinRunes 做 O(maxRunes) 早退校验（超长立即停止扫描并返回 false，交由业务层报错拒绝，绝不静默截断丢稿）。
package strx

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// TruncateRunes 按 Unicode 字符（rune）数量将字符串安全截断至最多 maxRunes 个字符。
// 采用 O(maxRunes) 增量解码直接切片原字符串，避免 []rune(s) 对超大输入触发整块堆内存分配，且绝不截断半个 UTF-8 字符。
func TruncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || s == "" {
		return ""
	}
	// 快速路径：UTF-8 单字符至少 1 字节，字节数不超过 maxRunes 时字符数必不超过 maxRunes
	if len(s) <= maxRunes {
		return s
	}
	idx := 0
	for n := 0; n < maxRunes && idx < len(s); n++ {
		_, size := utf8.DecodeRuneInString(s[idx:])
		idx += size
	}
	return s[:idx]
}

// CleanSingleLine 清洗单行附属元数据（如客户端 Device 标识）：
// 去除首尾空白、剔除换行/制表/控制字符，并按 Unicode 字符数安全截断至最多 maxRunes 个字符。
func CleanSingleLine(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}

	// 快速检查前 maxRunes 个字符是否含控制字符；若无控制字符则直接零拷贝切片返回
	idx := 0
	runes := 0
	hasControl := false
	for idx < len(s) && runes < maxRunes {
		r, size := utf8.DecodeRuneInString(s[idx:])
		if unicode.IsControl(r) || r == utf8.RuneError && size == 1 {
			hasControl = true
			break
		}
		idx += size
		runes++
	}
	if !hasControl {
		return s[:idx]
	}

	var b strings.Builder
	b.Grow(min(len(s), maxRunes*3))
	kept := 0
	for i := 0; i < len(s) && kept < maxRunes; {
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if r == utf8.RuneError && size == 1 {
			continue
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
		kept++
	}
	return strings.TrimSpace(b.String())
}

// WithinRunes 以 O(maxRunes) 早退方式校验可选字符串的 Unicode 字符数是否不超过 maxRunes，
// 并拦截 PostgreSQL UTF-8 文本列严禁的 NUL 字节（\x00）避免触发数据库 500 报错
// （面对 1MB 超大恶意请求时扫描到第 maxRunes+1 个字符即刻返回 false，无需扫完整个字符串）。
func WithinRunes(s string, maxRunes int) bool {
	if maxRunes < 0 || strings.IndexByte(s, 0) >= 0 {
		return false
	}
	if len(s) <= maxRunes {
		return true
	}
	idx := 0
	for n := 0; idx < len(s); n++ {
		if n >= maxRunes {
			return false
		}
		_, size := utf8.DecodeRuneInString(s[idx:])
		idx += size
	}
	return true
}

// ValidText 校验必填文本非空且 Unicode 字符数在 [1, maxRunes] 范围内。
func ValidText(s string, maxRunes int) bool {
	return s != "" && maxRunes >= 1 && WithinRunes(s, maxRunes)
}
