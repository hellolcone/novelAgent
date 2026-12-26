package rpclog

import (
	"context"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	agentpb "novelagent/agent/pb"
	userpb "novelagent/user/pb"
)

func TestFormatRequest_RedactsSensitiveStringsAndKeepsNumericFields(t *testing.T) {
	req := &agentpb.UpsertLLMConfigReq{
		UserId:    7,
		Preset:    "deepseek",
		BaseUrl:   "https://api.deepseek.com/v1",
		ApiKey:    "sk-super-secret-plain-key-123456",
		ChatModel: "deepseek-chat",
		MaxTokens: 4096,
	}

	got := FormatRequest(req)
	if strings.Contains(got, "sk-super-secret-plain-key-123456") {
		t.Fatalf("明文 api_key 泄露进日志: %s", got)
	}
	if !strings.Contains(got, `api_key="[REDACTED]"`) {
		t.Fatalf("期望 api_key 被脱敏，实际: %s", got)
	}
	if !strings.Contains(got, "max_tokens=4096") {
		t.Fatalf("数值字段 max_tokens 不应被误脱敏，实际: %s", got)
	}

	loginReq := &userpb.LoginReq{
		Email:    "a@b.com",
		Password: "MySecretPassword!123",
	}
	loginGot := FormatRequest(loginReq)
	if strings.Contains(loginGot, "MySecretPassword!123") {
		t.Fatalf("明文 password 泄露进日志: %s", loginGot)
	}
	if !strings.Contains(loginGot, `password="[REDACTED]"`) {
		t.Fatalf("期望 password 被脱敏，实际: %s", loginGot)
	}

	validateReq := &userpb.ValidateTokenReq{
		Token: "sid-secret-token-value",
	}
	validateGot := FormatRequest(validateReq)
	if strings.Contains(validateGot, "sid-secret-token-value") {
		t.Fatalf("明文 token 泄露进日志: %s", validateGot)
	}
	if !strings.Contains(validateGot, `token="[REDACTED]"`) {
		t.Fatalf("期望 token 被脱敏，实际: %s", validateGot)
	}
}

func TestFormatRequest_TruncatesLongContentAndTotalSize(t *testing.T) {
	longContent := strings.Repeat("夜色沉沉雨滴敲打窗棂\n", 10000) // ~310KB
	req := &agentpb.UpdateChapterReq{
		UserId:  9,
		Id:      42,
		Title:   "第三章 暗潮",
		Outline: strings.Repeat("细纲内容", 500),
		Content: longContent,
	}

	got := FormatRequest(req)
	if len(got) > defaultMaxTotalBytes+512 {
		t.Fatalf("截断后日志仍过长: len=%d", len(got))
	}
	if !strings.Contains(got, "...(len=") {
		t.Fatalf("期望包含截断标记 ...(len=，实际: %s", got)
	}
	if strings.Contains(got, "\n") {
		t.Fatalf("单行日志不应包含原始换行符: %q", got)
	}
}

func TestFormatRequest_NestedMessageTruncatesPrompt(t *testing.T) {
	req := &agentpb.UpsertPipelineNodeReq{
		UserId: 3,
		Node: &agentpb.PipelineNode{
			Key:          "writer",
			Name:         "主笔",
			SystemPrompt: strings.Repeat("你是一位资深网文作家。", 200),
		},
	}

	got := FormatRequest(req)
	if !strings.Contains(got, "node={") {
		t.Fatalf("期望展开一层嵌套消息 node，实际: %s", got)
	}
	if !strings.Contains(got, "...(len=") {
		t.Fatalf("期望嵌套消息中的超长 system_prompt 被截断，实际: %s", got)
	}
}

func TestUnaryServerInterceptor_PassesThrough(t *testing.T) {
	interceptor := UnaryServerInterceptor(10 * time.Millisecond)
	called := false
	resp, err := interceptor(
		context.Background(),
		&agentpb.TestLLMConfigReq{UserId: 1, ApiKey: "sk-test-secret"},
		&grpc.UnaryServerInfo{FullMethod: "/agent.Agent/TestLLMConfig"},
		func(ctx context.Context, req any) (any, error) {
			called = true
			return "ok", nil
		},
	)
	if err != nil || !called || resp != "ok" {
		t.Fatalf("拦截器未正确透传调用: called=%v resp=%v err=%v", called, resp, err)
	}

	// 验证透传服务端错误与业务错误不改变原始错误对象
	wantErr := status.Error(codes.Internal, "db failed")
	_, gotErr := interceptor(
		context.Background(),
		&agentpb.TestLLMConfigReq{UserId: 1},
		&grpc.UnaryServerInfo{FullMethod: "/agent.Agent/TestLLMConfig"},
		func(ctx context.Context, req any) (any, error) {
			return nil, wantErr
		},
	)
	if gotErr != wantErr {
		t.Fatalf("expected error %v, got %v", wantErr, gotErr)
	}
}
