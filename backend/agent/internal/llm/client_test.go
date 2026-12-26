package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStreamChat_ExceedsMaxResponseBytes(t *testing.T) {
	// 构造每次推送 8KB 文本的恶意/失控流式服务端，超过 160KB 后应立即中断返回 ErrStreamTooLarge
	chunkText := strings.Repeat("a", 8*1024)
	payload, err := json.Marshal(map[string]any{
		"choices": []map[string]any{
			{"delta": map[string]any{"content": chunkText}},
		},
	})
	if err != nil {
		t.Fatalf("marshal chunk: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		for i := 0; i < 200; i++ {
			if r.Context().Err() != nil {
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", payload); err != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	cli := NewClient(10*time.Second, "127.0.0.1", "localhost")
	cfg := RuntimeConfig{
		BaseURL:   srv.URL,
		APIKey:    "test-key",
		ChatModel: "test-model",
	}

	full, _, err := cli.StreamChat(context.Background(), cfg, "", []Message{{Role: "user", Content: "hi"}}, nil)
	if !errors.Is(err, ErrStreamTooLarge) {
		t.Fatalf("expected ErrStreamTooLarge, got err=%v", err)
	}
	if len(full) > maxStreamResponseBytes {
		t.Fatalf("accumulated full len=%d exceeded maxStreamResponseBytes=%d", len(full), maxStreamResponseBytes)
	}
	if msg := PublicErrorMessage(err); msg == "" {
		t.Fatalf("expected non-empty public error message")
	}
}
