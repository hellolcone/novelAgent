package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"
)

func TestIsBlockedIP(t *testing.T) {
	cases := []struct {
		ip      string
		blocked bool
	}{
		{"127.0.0.1", true},
		{"::1", true},
		{"::ffff:127.0.0.1", true},
		{"10.0.0.1", true},
		{"172.16.0.1", true},
		{"192.168.1.10", true},
		{"169.254.169.254", true}, // AWS / 腾讯云元数据地址
		{"100.100.100.200", true}, // 阿里云元数据地址（100.64.0.0/10）
		{"0.0.0.0", true},
		{"fe80::1", true},
		{"fc00::1", true},
		{"64:ff9b::169.254.169.254%en0", true}, // 带 Zone-ID 的 NAT64 地址不得绕过前缀表
		{"2606:4700:4700::1111%eth0", true},    // 任何带 Zone-ID 的 IPv6 一律拦截
		{"8.8.8.8", false},
		{"1.1.1.1", false},
		{"2606:4700:4700::1111", false},
	}

	for _, tc := range cases {
		addr := netip.MustParseAddr(tc.ip)
		if got := isBlockedIP(addr); got != tc.blocked {
			t.Errorf("isBlockedIP(%s) = %v, want %v", tc.ip, got, tc.blocked)
		}
	}
}

func TestSafeDialContext_BlocksLoopbackUnlessWhitelisted(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer ln.Close()

	baseDialer := &net.Dialer{Timeout: 2 * time.Second}

	// 默认空白名单：应拦截 127.0.0.1
	blockedDial := newSafeDialContext(baseDialer, nil)
	conn, err := blockedDial(context.Background(), "tcp", ln.Addr().String())
	if conn != nil {
		_ = conn.Close()
	}
	if !errors.Is(err, ErrPrivateAddressBlocked) {
		t.Fatalf("expected ErrPrivateAddressBlocked, got %v", err)
	}

	// 白名单显式放行 127.0.0.1：应允许拨号（兼容本地 Ollama）
	allowedDial := newSafeDialContext(baseDialer, []string{"127.0.0.1"})
	conn, err = allowedDial(context.Background(), "tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("expected whitelisted loopback dial to succeed, got %v", err)
	}
	_ = conn.Close()
}

func TestRejectRedirect(t *testing.T) {
	req, _ := http.NewRequest(http.MethodPost, "http://169.254.169.254/latest/meta-data/", nil)
	if err := rejectRedirect(req, nil); !errors.Is(err, ErrRedirectBlocked) {
		t.Fatalf("expected ErrRedirectBlocked, got %v", err)
	}
}

func TestBuiltinPresetsLookup(t *testing.T) {
	if p, ok := LookupPreset("DeepSeek"); !ok || p.BaseURL != BaseURLDeepSeek {
		t.Fatalf("expected deepseek url %q, got %+v (ok=%v)", BaseURLDeepSeek, p, ok)
	}
	if _, ok := LookupPreset(PresetCustom); ok {
		t.Fatal("expected custom preset to have no builtin preset")
	}
}

func TestEmbedBatchSplitsByMaxBatchSize(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var req embedBatchRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if len(req.Input) > maxEmbedBatchSize {
			http.Error(w, "batch size exceeded", http.StatusBadRequest)
			return
		}
		type item struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		}
		resp := struct {
			Data []item `json:"data"`
		}{
			Data: make([]item, len(req.Input)),
		}
		for i, text := range req.Input {
			var idx float32
			_, _ = fmt.Sscanf(text, "chunk-%f", &idx)
			resp.Data[i] = item{Index: i, Embedding: []float32{idx}}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	inputs := make([]string, 25)
	for i := range inputs {
		inputs[i] = fmt.Sprintf("chunk-%d", i)
	}

	cli := NewClient(5*time.Second, "127.0.0.1")
	vecs, err := cli.EmbedBatch(context.Background(), RuntimeConfig{
		BaseURL:        srv.URL,
		APIKey:         "test-key",
		EmbeddingModel: "text-embedding-v3",
	}, inputs)
	if err != nil {
		t.Fatalf("EmbedBatch failed: %v", err)
	}
	if got := calls.Load(); got != 3 {
		t.Fatalf("expected 3 batches (10+10+5), got %d calls", got)
	}
	if len(vecs) != 25 {
		t.Fatalf("expected 25 vectors, got %d", len(vecs))
	}
	for i, v := range vecs {
		if len(v) != 1 || int(v[0]) != i {
			t.Fatalf("vector[%d] = %v, want [%d]", i, v, i)
		}
	}
}

func TestStreamChatPrematureEOFAndFinishReason(t *testing.T) {
	newStreamServer := func(body string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprint(w, body)
		}))
	}

	cli := NewClient(5*time.Second, "127.0.0.1")
	msgs := []Message{{Role: "user", Content: "hi"}}

	// 1. 正常结束（stop + [DONE]）
	srvOK := newStreamServer("data: {\"choices\":[{\"delta\":{\"content\":\"你好\"}}]}\n\ndata: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	defer srvOK.Close()
	content, reason, err := cli.StreamChat(context.Background(), RuntimeConfig{BaseURL: srvOK.URL, APIKey: "k", ChatModel: "m"}, "", msgs, nil)
	if err != nil || content != "你好" || reason != "stop" {
		t.Fatalf("unexpected normal result: content=%q reason=%q err=%v", content, reason, err)
	}

	// 2. 达到 max_tokens 截断（finish_reason=length）
	srvLen := newStreamServer("data: {\"choices\":[{\"delta\":{\"content\":\"半截正文\"}}]}\n\ndata: {\"choices\":[{\"delta\":{},\"finish_reason\":\"length\"}]}\n\ndata: [DONE]\n\n")
	defer srvLen.Close()
	content, reason, err = cli.StreamChat(context.Background(), RuntimeConfig{BaseURL: srvLen.URL, APIKey: "k", ChatModel: "m"}, "", msgs, nil)
	if err != nil || content != "半截正文" || reason != "length" {
		t.Fatalf("unexpected length-truncated result: content=%q reason=%q err=%v", content, reason, err)
	}

	// 3. 上游静默断流（无 [DONE] 且无 finish_reason）-> 返回 ErrStreamTruncated
	srvEOF := newStreamServer("data: {\"choices\":[{\"delta\":{\"content\":\"断在半路\"}}]}\n\n")
	defer srvEOF.Close()
	content, reason, err = cli.StreamChat(context.Background(), RuntimeConfig{BaseURL: srvEOF.URL, APIKey: "k", ChatModel: "m"}, "", msgs, nil)
	if !errors.Is(err, ErrStreamTruncated) || content != "断在半路" || reason != "" {
		t.Fatalf("expected ErrStreamTruncated, got content=%q reason=%q err=%v", content, reason, err)
	}
}
