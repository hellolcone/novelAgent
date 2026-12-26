// Package token generates, validates, and hashes opaque tokens.
package token

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// SessionPrefix 为单点登录会话令牌的统一前缀（格式：sid_<64位小写十六进制>）。
const SessionPrefix = "sid_"

// hexTokenLen 为 32 字节（256-bit）随机数编码为十六进制后的固定字符长度。
const hexTokenLen = 64

// New returns a random 256-bit token (hex) with a prefix, e.g. sid_xxx.
func New(prefix string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(b), nil
}

// IsValid 零分配校验令牌格式是否严格匹配 New(prefix) 生成的「指定前缀 + 64 位小写十六进制」，
// 用于在网关入口毫秒级拦截畸形/伪造令牌，避免无意义穿透到 RPC 与 Redis。
func IsValid(t, prefix string) bool {
	if len(t) != len(prefix)+hexTokenLen || !strings.HasPrefix(t, prefix) {
		return false
	}
	for i := len(prefix); i < len(t); i++ {
		c := t[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// Hash returns the hex SHA-256 of a token; only hashes are stored.
func Hash(t string) string {
	sum := sha256.Sum256([]byte(t))
	return hex.EncodeToString(sum[:])
}
