// Package cryptox 提供基于 AES-256-GCM 的对称加解密与密钥脱敏展示能力，
// 用于对数据库中的用户 API Key 等敏感配置进行加密存储。
package cryptox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
)

// MinSecretLength 要求加密主口令至少 16 个字符，避免弱口令或空口令上线。
const MinSecretLength = 16

var (
	// ErrEmptySecret 表示未提供加密密钥。
	ErrEmptySecret = errors.New("cryptox: encryption secret is empty")
	// ErrWeakSecret 表示加密密钥过短或仍为示例占位符。
	ErrWeakSecret = errors.New("cryptox: encryption secret is too short or still using placeholder")
)

// ValidateSecret 校验加密主口令非空、长度不少于 MinSecretLength 且非示例占位符。
func ValidateSecret(secret string) error {
	s := strings.TrimSpace(secret)
	if s == "" {
		return ErrEmptySecret
	}
	if len(s) < MinSecretLength || strings.HasPrefix(s, "<CHANGE_TO_") {
		return fmt.Errorf("%w (minimum length %d)", ErrWeakSecret, MinSecretLength)
	}
	return nil
}

// MustValidateSecret 用于服务启动阶段强校验加密主口令，不合法直接 panic 阻止带病启动。
func MustValidateSecret(secret string) {
	if err := ValidateSecret(secret); err != nil {
		panic(fmt.Sprintf("invalid Crypto.Secret configuration: %v", err))
	}
}

// deriveKey 使用 SHA-256 将非空口令派生为固定 32 字节（AES-256）密钥。
func deriveKey(secret string) ([]byte, error) {
	s := strings.TrimSpace(secret)
	if s == "" {
		return nil, ErrEmptySecret
	}
	sum := sha256.Sum256([]byte(s))
	return sum[:], nil
}

// Cipher 持有启动时一次性构造好的 AES-256-GCM AEAD 实例（并发安全），避免每次加解密重复初始化密钥表。
type Cipher struct {
	aead cipher.AEAD
}

// NewCipher 基于密钥派生 AES-256 密钥并构造可复用的 GCM AEAD 实例。
func NewCipher(secret string) (*Cipher, error) {
	key, err := deriveKey(secret)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Cipher{aead: gcm}, nil
}

// MustNewCipher 在服务启动阶段强校验口令并构造 Cipher，不合法直接 panic。
func MustNewCipher(secret string) *Cipher {
	MustValidateSecret(secret)
	c, err := NewCipher(secret)
	if err != nil {
		panic(fmt.Sprintf("failed to initialize cryptox.Cipher: %v", err))
	}
	return c
}

// Encrypt 使用预构造的 AEAD 加密明文，返回 Base64 编码的密文（nonce || ciphertext）。
func (c *Cipher) Encrypt(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := c.aead.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt 使用预构造的 AEAD 解密 Base64 密文。
func (c *Cipher) Decrypt(encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	nonceSize := c.aead.NonceSize()
	if len(raw) < nonceSize {
		return "", errors.New("invalid ciphertext")
	}
	nonce, ciphertext := raw[:nonceSize], raw[nonceSize:]
	plain, err := c.aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// MaskKey 对 API Key 做脱敏展示（保留前 4 位与后 4 位），避免向前端泄露完整密钥。
func MaskKey(key string) string {
	k := strings.TrimSpace(key)
	if k == "" {
		return ""
	}
	rs := []rune(k)
	if len(rs) <= 8 {
		return "****"
	}
	return string(rs[:4]) + "****" + string(rs[len(rs)-4:])
}
