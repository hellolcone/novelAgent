package llmconfig

import (
	"context"
	"testing"
	"time"

	"novelagent/agent/internal/model"
	"novelagent/common/cryptox"
	"novelagent/common/dberr"
)

type fakeStore struct {
	rec *model.ConfigLLM
	err error
}

func (f fakeStore) FindByUser(_ context.Context, _ int64) (*model.ConfigLLM, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.rec, nil
}

func TestServiceLoadAndDecrypt(t *testing.T) {
	cipher := cryptox.MustNewCipher("test-secret-key-1234567890")
	enc, err := cipher.Encrypt("sk-live-secret")
	if err != nil {
		t.Fatalf("encrypt failed: %v", err)
	}

	svc := New(fakeStore{
		rec: &model.ConfigLLM{
			UserID:             7,
			BaseURL:            "https://api.deepseek.com/v1",
			APIKeyEnc:          enc,
			ChatModel:          "deepseek-chat",
			EmbeddingDimension: 1024,
			Temperature:        0.7,
			TopP:               0.9,
			MaxTokens:          4096,
			UpdatedAt:          time.Now(),
		},
	}, nil, cipher)

	cfg, err := svc.Load(context.Background(), 7)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.APIKey != "sk-live-secret" || cfg.ChatModel != "deepseek-chat" || cfg.EmbeddingDimension != 1024 {
		t.Fatalf("unexpected cfg: %+v", cfg)
	}

	emptySvc := New(fakeStore{err: dberr.ErrNotFound}, nil, cipher)
	emptyCfg, err := emptySvc.Load(context.Background(), 7)
	if err != nil || emptyCfg.HasChatConfig() {
		t.Fatalf("expected empty RuntimeConfig on ErrNotFound, got cfg=%+v err=%v", emptyCfg, err)
	}
}

func TestIsValidHTTPURL(t *testing.T) {
	if !IsValidHTTPURL("https://api.openai.com/v1") || !IsValidHTTPURL("http://127.0.0.1:11434/v1") {
		t.Fatal("expected valid http/https URLs to pass")
	}
	if IsValidHTTPURL("ftp://example.com") || IsValidHTTPURL("not-a-url") || IsValidHTTPURL("https://") {
		t.Fatal("expected invalid URLs to fail")
	}
}

func TestSameOriginAndIsValidHTTPURL(t *testing.T) {
	sameCases := [][2]string{
		{"https://api.deepseek.com/v1", "https://api.deepseek.com/v2"},
		{"https://API.DeepSeek.com/v1", "https://api.deepseek.com:443/v1"},
		{"http://localhost:11434/v1", "http://localhost:11434/api"},
		{"http://example.com/v1", "http://example.com:80/v1"},
	}
	for _, tc := range sameCases {
		if !SameOrigin(tc[0], tc[1]) {
			t.Errorf("期望同源: %q vs %q", tc[0], tc[1])
		}
	}

	diffCases := [][2]string{
		{"https://api.deepseek.com/v1", "https://evil.example.com/v1"},
		{"https://api.deepseek.com/v1", "http://api.deepseek.com/v1"},       // 协议降级
		{"https://api.deepseek.com/v1", "https://api.deepseek.com:8443/v1"}, // 端口不同
		{"", "https://api.deepseek.com/v1"},
	}
	for _, tc := range diffCases {
		if SameOrigin(tc[0], tc[1]) {
			t.Errorf("期望不同源: %q vs %q", tc[0], tc[1])
		}
	}

	invalidURLs := []string{
		"https://:443/v1",
		"https://user:pass@api.openai.com/v1",
		"https://api.openai.com/v1?x=1",
		"https://api.openai.com/v1#frag",
		"ftp://api.openai.com/v1",
	}
	for _, u := range invalidURLs {
		if IsValidHTTPURL(u) {
			t.Errorf("期望非法 BaseURL 被拦截: %q", u)
		}
	}
}
