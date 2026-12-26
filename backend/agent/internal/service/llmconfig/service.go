// Package llmconfig 封装用户级大模型配置的读取、AES-256-GCM 加解密与多机共享 Redis 版本化密文缓存，
// 对上层 logic 与 memory 服务屏蔽缓存协议和加解密细节，不依赖任何 pb 传输结构。
package llmconfig

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"github.com/zeromicro/go-zero/core/stores/redis"

	"novelagent/agent/internal/llm"
	"novelagent/agent/internal/model"
	"novelagent/common/cryptox"
	"novelagent/common/dberr"
	"novelagent/common/redisx"
)

const (
	DefaultPreset             = llm.PresetCustom
	DefaultEmbeddingDimension = 1536
	DefaultTemperature        = float32(0.8)
	DefaultTopP               = float32(0.95)
	DefaultMaxTokens          = int32(4096)

	// Redis 共享缓存 TTL（多实例共享，Upsert 时带 PG updated_at 版本号原子回写）
	redisTTLSec      = 300
	emptyRedisTTLSec = 60
)

// Store 定义 llmconfig 服务依赖的最小持久化查询接口（*repo.LLMConfigRepo 天然满足，便于单测 mock）。
type Store interface {
	FindByUser(ctx context.Context, userID int64) (*model.ConfigLLM, error)
}

// cachedConfig 写入 Redis 共享缓存的结构：仅存 APIKeyEnc 密文，绝不将明文密钥写入 Redis。
type cachedConfig struct {
	Empty              bool    `json:"empty,omitempty"`
	BaseURL            string  `json:"base_url,omitempty"`
	APIKeyEnc          string  `json:"api_key_enc,omitempty"`
	ChatModel          string  `json:"chat_model,omitempty"`
	EmbeddingModel     string  `json:"embedding_model,omitempty"`
	EmbeddingDimension int32   `json:"embedding_dimension,omitempty"`
	Temperature        float32 `json:"temperature,omitempty"`
	TopP               float32 `json:"top_p,omitempty"`
	MaxTokens          int32   `json:"max_tokens,omitempty"`
}

// luaSetVersionedConfig 以版本号（PG updated_at 微秒时间戳）做条件原子写入，彻底杜绝并发旧读覆盖新写：
//   - 兼容平滑升级：若发现旧版残留的非 hash 类型键（string），先 DEL 避免 WRONGTYPE；
//   - 仅当 Key 不存在，或新版本号 >= 现有版本号（且空占位 ver=0 绝不覆盖已有记录）时才写入并刷新 TTL。
const luaSetVersionedConfig = `
local t = redis.call('TYPE', KEYS[1]).ok
if t ~= 'none' and t ~= 'hash' then
	redis.call('DEL', KEYS[1])
end
local curVer = redis.call('HGET', KEYS[1], 'ver')
local newVer = tonumber(ARGV[1])
if curVer then
	if newVer == 0 or newVer < tonumber(curVer) then
		return 0
	end
end
redis.call('HSET', KEYS[1], 'ver', ARGV[1], 'payload', ARGV[2])
redis.call('EXPIRE', KEYS[1], tonumber(ARGV[3]))
return 1
`

// Service 负责用户大模型配置的加载、加解密与版本化缓存维护。
type Service struct {
	store  Store
	redis  *redis.Redis
	cipher *cryptox.Cipher
}

// New 构造 llmconfig 领域服务实例。
func New(store Store, rds *redis.Redis, cipher *cryptox.Cipher) *Service {
	return &Service{
		store:  store,
		redis:  rds,
		cipher: cipher,
	}
}

// Encrypt 使用服务启动时预构造的 AES-256-GCM Cipher 加密明文 API Key。
func (s *Service) Encrypt(plain string) (string, error) {
	if s == nil || s.cipher == nil {
		return "", cryptox.ErrEmptySecret
	}
	return s.cipher.Encrypt(plain)
}

// Decrypt 解密数据库或 Redis 中存储的密文 API Key。
func (s *Service) Decrypt(encoded string) (string, error) {
	if s == nil || s.cipher == nil {
		return "", cryptox.ErrEmptySecret
	}
	return s.cipher.Decrypt(encoded)
}

// Cache 在 Upsert 成功后直接以 PG 返回的权威 updated_at 作为版本号回写 Redis（防旧读覆盖并预热缓存）。
func (s *Service) Cache(ctx context.Context, rec *model.ConfigLLM) {
	if s == nil || rec == nil || rec.UserID <= 0 {
		return
	}
	s.writeCache(ctx, rec.UserID, rec.UpdatedAt.UnixMicro(), toCachedConfig(rec), redisTTLSec)
}

// Load 读取指定用户的模型配置并解密 API Key（优先命中多机共享 Redis 密文缓存）。
// 若用户尚未保存配置，返回零值 RuntimeConfig 与 nil error（由调用方按需提示用户配置或降级）。
func (s *Service) Load(ctx context.Context, userID int64) (llm.RuntimeConfig, error) {
	if s == nil || userID <= 0 {
		return llm.RuntimeConfig{}, nil
	}

	cacheKey := redisx.KeyAgentLLMConfig.Int64Key(userID)
	if s.redis != nil {
		if raw, err := s.redis.HgetCtx(ctx, cacheKey, "payload"); err == nil && raw != "" {
			var cached cachedConfig
			if json.Unmarshal([]byte(raw), &cached) == nil {
				return s.decodeCached(cached)
			}
		}
		// Redis 异常或遇到旧版 string 键时静默降级回库查询，并在回写时自动升级为带版本号的 Hash
	}

	rec, err := s.store.FindByUser(ctx, userID)
	if errors.Is(err, dberr.ErrNotFound) {
		s.writeCache(ctx, userID, 0, cachedConfig{Empty: true}, emptyRedisTTLSec)
		return llm.RuntimeConfig{}, nil
	}
	if err != nil {
		return llm.RuntimeConfig{}, err
	}

	cached := toCachedConfig(rec)
	s.writeCache(ctx, userID, rec.UpdatedAt.UnixMicro(), cached, redisTTLSec)
	return s.decodeCached(cached)
}

func (s *Service) writeCache(ctx context.Context, userID, verMicro int64, cached cachedConfig, ttlSec int) {
	if s.redis == nil || userID <= 0 {
		return
	}
	raw, err := json.Marshal(cached)
	if err != nil {
		return
	}
	cacheKey := redisx.KeyAgentLLMConfig.Int64Key(userID)
	_, _ = s.redis.EvalCtx(ctx, luaSetVersionedConfig, []string{cacheKey}, verMicro, string(raw), ttlSec)
}

func (s *Service) decodeCached(c cachedConfig) (llm.RuntimeConfig, error) {
	if c.Empty {
		return llm.RuntimeConfig{}, nil
	}
	plainKey, err := s.Decrypt(c.APIKeyEnc)
	if err != nil {
		return llm.RuntimeConfig{}, err
	}
	dim := int(c.EmbeddingDimension)
	if dim <= 0 {
		dim = DefaultEmbeddingDimension
	}
	temp := c.Temperature
	return llm.RuntimeConfig{
		BaseURL:            strings.TrimSpace(c.BaseURL),
		APIKey:             strings.TrimSpace(plainKey),
		ChatModel:          strings.TrimSpace(c.ChatModel),
		EmbeddingModel:     strings.TrimSpace(c.EmbeddingModel),
		EmbeddingDimension: dim,
		Temperature:        &temp,
		TopP:               c.TopP,
		MaxTokens:          c.MaxTokens,
	}, nil
}

func toCachedConfig(rec *model.ConfigLLM) cachedConfig {
	return cachedConfig{
		BaseURL:            rec.BaseURL,
		APIKeyEnc:          rec.APIKeyEnc,
		ChatModel:          rec.ChatModel,
		EmbeddingModel:     rec.EmbeddingModel,
		EmbeddingDimension: rec.EmbeddingDimension,
		Temperature:        rec.Temperature,
		TopP:               rec.TopP,
		MaxTokens:          rec.MaxTokens,
	}
}

// IsValidHTTPURL 校验 BaseURL 必须为合法的 http:// 或 https:// 地址，且不含内嵌凭据、查询参数或片段。
func IsValidHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") &&
		u.Hostname() != "" &&
		u.User == nil &&
		u.RawQuery == "" &&
		u.Fragment == ""
}

// SameOrigin 判断两个 HTTP(S) URL 是否同源（协议、主机名、端口完全一致，自动归一默认端口 80/443）。
// 用于在切换 BaseURL 时阻止静默复用旧的已加密 API Key，防止密钥外泄到第三方域名或被降级到明文 HTTP。
func SameOrigin(rawA, rawB string) bool {
	schemeA, hostA, portA, okA := parseOrigin(rawA)
	schemeB, hostB, portB, okB := parseOrigin(rawB)
	return okA && okB && schemeA == schemeB && hostA == hostB && portA == portB
}

func parseOrigin(raw string) (scheme, host, port string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", "", "", false
	}
	scheme = strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", "", "", false
	}
	host = strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" {
		return "", "", "", false
	}
	port = u.Port()
	if port == "" {
		if scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	return scheme, host, port, true
}
