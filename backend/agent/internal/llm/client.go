// Package llm 封装通用 OpenAI 兼容协议的流式对话（Chat Completions）、连通性测试与向量化（Embeddings）客户端。
// 兼容 OpenAI、DeepSeek、通义千问、火山方舟、硅基流动、Ollama 等所有 OpenAI 协议接口。
package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/threading"

	"novelagent/common/errx"
)

const (
	defaultIdleTimeout = 60 * time.Second
	maxStreamDuration  = 15 * time.Minute
	chatTimeout        = 60 * time.Second
	embedTimeout       = 30 * time.Second
	testTimeout        = 10 * time.Second
	// maxEmbedBatchSize 限制单次 /embeddings 请求的最大条数，兼容通义千问 DashScope（10 条上限）等所有主流厂商。
	maxEmbedBatchSize = 10
	// maxEmbedConcurrency 限制单次 EmbedBatch 多批请求的最大并发数，兼顾长章速度与厂商 RPM 限流。
	maxEmbedConcurrency = 3
	// maxJSONResponseBytes 限制非流式 JSON 响应体的最大读取字节数（16MB），防止恶意上游返回超大报文耗尽内存。
	maxJSONResponseBytes = 16 << 20
	// maxStreamResponseBytes 限制单次流式对话累计正文输出的最大字节数（160KB，约 5.4 万汉字），防止异常上游导致 OOM。
	maxStreamResponseBytes = 160 << 10
	// maxStreamRawBytes 限制单次流式响应原始 SSE 报文的最大读取字节数（2MB），防止无限心跳/无效帧耗尽 CPU 与带宽。
	maxStreamRawBytes = 2 << 20
)

// 分类错误哨兵，便于业务层向前端返回统一脱敏文案（定义在 common/errx），同时在服务端日志保留完整原始错误。
var (
	// ErrConfigIncomplete 表示用户尚未在设置中补全大模型接口地址、模型名或 API Key。
	ErrConfigIncomplete = errors.New(errx.MsgLLMConfigIncomplete)
	// ErrIdleTimeout 表示流式响应在 idleTimeout 内未收到新数据。
	ErrIdleTimeout = errors.New("LLM 流式输出空闲超时")
	// ErrStreamTruncated 表示上游在未发送 [DONE] 且未给出 finish_reason 的情况下提前关闭了连接。
	ErrStreamTruncated = errors.New("LLM 流式输出意外中断")
	// ErrStreamTooLarge 表示上游流式输出超过单次安全字节上限。
	ErrStreamTooLarge = errors.New("LLM 流式输出超过长度上限")
	// ErrUnauthorized 表示上游返回 HTTP 401/403（API Key 无效或无权限）。
	ErrUnauthorized = errors.New("LLM 鉴权失败")
	// ErrRateLimited 表示上游返回 HTTP 429（频率受限或额度不足）。
	ErrRateLimited = errors.New("LLM 请求频率受限或额度不足")
	// ErrUpstreamStatus 表示上游返回其它非 200 HTTP 状态码。
	ErrUpstreamStatus = errors.New("LLM 上游接口异常")
)

// HTTPStatusError 封装上游非 200 HTTP 响应错误，通过 Unwrap 兼容 errors.Is 哨兵判定，并支持 errors.As 精准获取状态码。
type HTTPStatusError struct {
	Code int
	Body string
	Base error
}

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("%v (HTTP %d): %s", e.Base, e.Code, e.Body)
}

func (e *HTTPStatusError) Unwrap() error {
	return e.Base
}

func classifyHTTPStatus(statusCode int, body string) error {
	var base error
	switch statusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		base = ErrUnauthorized
	case http.StatusTooManyRequests:
		base = ErrRateLimited
	default:
		base = ErrUpstreamStatus
	}
	return &HTTPStatusError{Code: statusCode, Body: body, Base: base}
}

// PublicErrorMessage 将底层 LLM 错误映射为 common/errx 中统一管理的中文提示（不泄露上游原始报文）。
func PublicErrorMessage(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrConfigIncomplete):
		return errx.MsgLLMConfigIncomplete
	case errors.Is(err, ErrPrivateAddressBlocked):
		return errx.MsgLLMPrivateAddressBlocked
	case errors.Is(err, ErrRedirectBlocked):
		return errx.MsgLLMInvalidBaseURL
	case errors.Is(err, ErrUnauthorized):
		return errx.MsgLLMUnauthorized
	case errors.Is(err, ErrRateLimited):
		return errx.MsgLLMRateLimited
	case errors.Is(err, ErrIdleTimeout), errors.Is(err, context.DeadlineExceeded):
		return errx.MsgLLMTimeout
	case errors.Is(err, ErrStreamTruncated):
		return errx.MsgLLMStreamTruncated
	case errors.Is(err, ErrStreamTooLarge):
		return "AI 单次输出内容过长，已自动中断，请缩小生成范围后重试"
	case errors.Is(err, ErrUpstreamStatus):
		return errx.MsgLLMUpstreamUnavailable
	default:
		return errx.MsgLLMCallFailed
	}
}

// Message 表示一条标准 Chat Completions 消息。
type Message struct {
	Role    string `json:"role"`    // system | user | assistant
	Content string `json:"content"` // 消息正文
}

// RuntimeConfig 表示单次调用使用的用户级大模型运行时配置（来源于数据库 config_llm 表）。
type RuntimeConfig struct {
	BaseURL            string
	APIKey             string
	ChatModel          string
	EmbeddingModel     string
	EmbeddingDimension int
	Temperature        *float32 // nil 表示未显式设置（请求体 omitempty），支持显式传 0
	TopP               float32
	MaxTokens          int32
}

// HasChatConfig 返回对话调用所需的最小配置是否完整。
func (r RuntimeConfig) HasChatConfig() bool {
	return strings.TrimSpace(r.BaseURL) != "" &&
		strings.TrimSpace(r.APIKey) != "" &&
		strings.TrimSpace(r.ChatModel) != ""
}

// HasEmbedConfig 返回向量化调用所需的最小配置是否完整。
func (r RuntimeConfig) HasEmbedConfig() bool {
	return strings.TrimSpace(r.BaseURL) != "" &&
		strings.TrimSpace(r.APIKey) != "" &&
		strings.TrimSpace(r.EmbeddingModel) != ""
}

// Client 封装 LLM 与 Embedding 的 HTTP 连接池与超时控制。
type Client struct {
	streamCli   *http.Client
	shortCli    *http.Client
	idleTimeout time.Duration
}

// NewClient 初始化共享 HTTP Transport 与流式/短请求客户端；
// 默认启用 SSRF 防护（拦截私网/本机/云元数据地址及 3xx 重定向），如需访问本地 Ollama 可通过 allowedPrivateHosts 显式放行。
func NewClient(idleTimeout time.Duration, allowedPrivateHosts ...string) *Client {
	if idleTimeout <= 0 {
		idleTimeout = defaultIdleTimeout
	}

	baseDialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// 禁用环境变量代理（HTTP_PROXY/HTTPS_PROXY）：走代理时 DialContext 校验的是代理地址而非目标 BaseURL，
	// 可能导致 SSRF 校验被绕过，或在本机开启 127.0.0.1 代理时误拦截正常的公网大模型请求。
	transport.Proxy = nil
	transport.DialContext = newSafeDialContext(baseDialer, allowedPrivateHosts)
	transport.TLSHandshakeTimeout = 10 * time.Second
	transport.ResponseHeaderTimeout = idleTimeout
	transport.MaxIdleConnsPerHost = 64

	return &Client{
		idleTimeout: idleTimeout,
		streamCli: &http.Client{
			Timeout:       0, // 流式响应不设整体超时，改由 Transport 首包超时 + 读流空闲超时控制
			Transport:     transport,
			CheckRedirect: rejectRedirect,
		},
		shortCli: &http.Client{
			Timeout:       0, // 非流式请求超时由各方法通过 context.WithTimeout 分别控制（test 10s / embed 30s / chat 60s）
			Transport:     transport,
			CheckRedirect: rejectRedirect,
		},
	}
}

// chatRequest 为 OpenAI /chat/completions 请求体。
type chatRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Stream      bool      `json:"stream"`
	Temperature *float32  `json:"temperature,omitempty"`
	TopP        *float32  `json:"top_p,omitempty"`
	MaxTokens   int32     `json:"max_tokens,omitempty"`
}

// chatStreamChunk 为流式返回的单个 SSE JSON 块。
type chatStreamChunk struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// chatSimpleResp 为非流式 /chat/completions 响应体（用于连通性测试）。
type chatSimpleResp struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// StreamChat 发起流式对话请求，每收到一个增量文本块立即回调 onDelta，
// 最终返回拼接后的完整回复内容、结束原因（如 stop / length）及错误。支持通过 ctx 随时取消生成。
// 若上游未发送 [DONE] 且未给出任何 finish_reason 就提前断开连接，返回 ErrStreamTruncated 防止残缺正文被当成正常完成。
func (c *Client) StreamChat(ctx context.Context, cfg RuntimeConfig, modelOverride string, messages []Message, onDelta func(string) error) (string, string, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	apiKey := strings.TrimSpace(cfg.APIKey)
	model := strings.TrimSpace(modelOverride)
	if model == "" {
		model = strings.TrimSpace(cfg.ChatModel)
	}
	if baseURL == "" || apiKey == "" || model == "" {
		return "", "", ErrConfigIncomplete
	}

	reqBody := chatRequest{
		Model:     model,
		Messages:  messages,
		Stream:    true,
		MaxTokens: cfg.MaxTokens,
	}
	if cfg.Temperature != nil && *cfg.Temperature >= 0 {
		t := *cfg.Temperature
		reqBody.Temperature = &t
	}
	if cfg.TopP > 0 {
		p := cfg.TopP
		reqBody.TopP = &p
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return "", "", err
	}

	endpoint := baseURL + "/chat/completions"
	streamCtx, cancel := context.WithTimeout(ctx, maxStreamDuration)
	defer cancel()

	req, err := http.NewRequestWithContext(streamCtx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := c.streamCli.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", "", classifyHTTPStatus(resp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	var idleTimedOut atomic.Bool
	timer := time.AfterFunc(c.idleTimeout, func() {
		idleTimedOut.Store(true)
		cancel()
	})
	defer timer.Stop()

	var full strings.Builder
	var sawDone bool
	var finishReason string
	var badChunkCount int
	limitedBody := &io.LimitedReader{R: resp.Body, N: maxStreamRawBytes + 1}
	scanner := bufio.NewScanner(limitedBody)
	// 放宽单行缓冲至 1MB，避免长 JSON 行被截断
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		if limitedBody.N <= 0 {
			cancel()
			return full.String(), finishReason, fmt.Errorf("%w（原始流超过 %d 字节）", ErrStreamTooLarge, maxStreamRawBytes)
		}
		timer.Reset(c.idleTimeout)
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			sawDone = true
			break
		}

		var chunk chatStreamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			badChunkCount++
			// 仅记录单次流前 3 条解析异常样本，既便于排查上游非标 SSE 帧，又防止刷屏
			if badChunkCount <= 3 {
				logx.WithContext(ctx).Infof("LLM 流式响应 chunk 解析失败已跳过 (count=%d): err=%v, sample=%q",
					badChunkCount, err, truncateLogSample(data, 120))
			}
			continue
		}
		if chunk.Error != nil && chunk.Error.Message != "" {
			return full.String(), finishReason, errors.New(chunk.Error.Message)
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		if fr := strings.TrimSpace(chunk.Choices[0].FinishReason); fr != "" {
			finishReason = fr
		}
		delta := chunk.Choices[0].Delta.Content
		if delta != "" {
			if full.Len()+len(delta) > maxStreamResponseBytes {
				cancel()
				return full.String(), finishReason, fmt.Errorf("%w（累计正文超过 %d 字节）", ErrStreamTooLarge, maxStreamResponseBytes)
			}
			full.WriteString(delta)
			if onDelta != nil {
				if err := onDelta(delta); err != nil {
					return full.String(), finishReason, err
				}
			}
		}
	}
	if limitedBody.N <= 0 {
		cancel()
		return full.String(), finishReason, fmt.Errorf("%w（原始流超过 %d 字节）", ErrStreamTooLarge, maxStreamRawBytes)
	}
	if err := scanner.Err(); err != nil {
		if idleTimedOut.Load() {
			return full.String(), finishReason, fmt.Errorf("%w（超过 %v 无新数据）", ErrIdleTimeout, c.idleTimeout)
		}
		if errors.Is(err, bufio.ErrTooLong) {
			return full.String(), finishReason, fmt.Errorf("%w: %v", ErrStreamTruncated, err)
		}
		return full.String(), finishReason, err
	}
	if !sawDone && finishReason == "" {
		return full.String(), "", ErrStreamTruncated
	}
	if sawDone {
		// 排空 [DONE] 之后的尾部换行与 chunked 结束帧至 EOF，确保 net/http.Transport 复用 Keep-Alive 长连接
		drainBodyTail(resp.Body)
	}
	return full.String(), finishReason, nil
}

// postJSON 封装非流式 OpenAI 兼容接口的公共 POST JSON 模板：
// 统一完成 URL 拼接、序列化、鉴权头设置、非 200 状态码分类与受限响应体解码。
func (c *Client) postJSON(ctx context.Context, baseURL, apiKey, path string, reqBody, respOut any) error {
	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return err
	}

	endpoint := strings.TrimRight(strings.TrimSpace(baseURL), "/") + path
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))

	resp, err := c.shortCli.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return classifyHTTPStatus(resp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	if err := json.NewDecoder(io.LimitReader(resp.Body, maxJSONResponseBytes)).Decode(respOut); err != nil {
		return fmt.Errorf("响应解析失败: %w", err)
	}
	// Decode 读完末尾 '}' 即返回，排空剩余换行/EOF 以便 net/http.Transport 复用 Keep-Alive 长连接
	drainBodyTail(resp.Body)
	return nil
}

// drainBodyTail 在正常响应结束后排空最多 4KB 尾部残余字节至 EOF，使 Go HTTP 连接池可以复用 TCP/TLS 长连接。
func drainBodyTail(r io.Reader) {
	_, _ = io.Copy(io.Discard, io.LimitReader(r, 4096))
}

// TestConnection 发起一次极短的非流式对话探测请求，验证 BaseURL、APIKey 与模型名是否可用。
func (c *Client) TestConnection(ctx context.Context, cfg RuntimeConfig) (time.Duration, error) {
	if !cfg.HasChatConfig() {
		return 0, ErrConfigIncomplete
	}

	testCtx, cancel := context.WithTimeout(ctx, testTimeout)
	defer cancel()

	var parsed chatSimpleResp
	start := time.Now()
	err := c.postJSON(testCtx, cfg.BaseURL, cfg.APIKey, "/chat/completions", chatRequest{
		Model:     strings.TrimSpace(cfg.ChatModel),
		Messages:  []Message{{Role: "user", Content: "ping"}},
		Stream:    false,
		MaxTokens: 8,
	}, &parsed)
	latency := time.Since(start)
	if err != nil {
		return latency, err
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return latency, errors.New(parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return latency, errors.New("接口返回成功但未包含模型回复内容")
	}
	return latency, nil
}

// Chat 发起一次非流式对话请求（适用于章节摘要提炼等短输出任务），独立使用 chatTimeout（60s）避免慢模型被 30s 截断。
func (c *Client) Chat(ctx context.Context, cfg RuntimeConfig, messages []Message, maxTokens int32) (string, error) {
	if !cfg.HasChatConfig() {
		return "", ErrConfigIncomplete
	}

	chatCtx, cancel := context.WithTimeout(ctx, chatTimeout)
	defer cancel()

	temp := float32(0.3)
	var parsed chatSimpleResp
	if err := c.postJSON(chatCtx, cfg.BaseURL, cfg.APIKey, "/chat/completions", chatRequest{
		Model:       strings.TrimSpace(cfg.ChatModel),
		Messages:    messages,
		Stream:      false,
		Temperature: &temp,
		MaxTokens:   maxTokens,
	}, &parsed); err != nil {
		return "", err
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return "", errors.New(parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("接口返回成功但未包含模型回复内容")
	}
	return strings.TrimSpace(parsed.Choices[0].Message.Content), nil
}

// embedBatchRequest 为 OpenAI /embeddings 批量请求体。
// Dimensions 为可选输出维度（OpenAI text-embedding-3 / 智谱 embedding-3 / 通义千问 text-embedding-v3 等支持）。
type embedBatchRequest struct {
	Model      string   `json:"model"`
	Input      []string `json:"input"`
	Dimensions int      `json:"dimensions,omitempty"`
}

// embedResponse 为 OpenAI /embeddings 响应体。
type embedResponse struct {
	Data []struct {
		Index     int       `json:"index"`
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// EmbedBatch 批量将多段文本转换为浮点向量，按 maxEmbedBatchSize（10 条）分批并以有限并发（最多 3 路）请求，
// 按原序拼接结果；既兼容通义千问等厂商的单次 10 条上限，又避免长章节串行请求耗尽后台同步超时预算。
func (c *Client) EmbedBatch(ctx context.Context, cfg RuntimeConfig, inputs []string) ([][]float32, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	if !cfg.HasEmbedConfig() {
		return nil, errors.New("未配置向量模型或 API Key")
	}
	model := strings.TrimSpace(cfg.EmbeddingModel)

	if len(inputs) <= maxEmbedBatchSize {
		return c.embedBatchOnce(ctx, cfg.BaseURL, cfg.APIKey, model, cfg.EmbeddingDimension, inputs, nil)
	}

	out := make([][]float32, len(inputs))
	batchCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg       sync.WaitGroup
		errOnce  sync.Once
		firstErr error
		dropDim  atomic.Bool
	)
	sem := make(chan struct{}, maxEmbedConcurrency)

loop:
	for start := 0; start < len(inputs); start += maxEmbedBatchSize {
		end := start + maxEmbedBatchSize
		if end > len(inputs) {
			end = len(inputs)
		}

		select {
		case sem <- struct{}{}:
		case <-batchCtx.Done():
			break loop
		}
		if batchCtx.Err() != nil {
			<-sem
			break loop
		}

		s, e := start, end
		wg.Add(1)
		threading.GoSafe(func() {
			defer wg.Done()
			defer func() { <-sem }()

			batchVecs, err := c.embedBatchOnce(batchCtx, cfg.BaseURL, cfg.APIKey, model, cfg.EmbeddingDimension, inputs[s:e], &dropDim)
			if err != nil {
				errOnce.Do(func() {
					firstErr = err
					cancel()
				})
				return
			}
			copy(out[s:e], batchVecs)
		})
	}

	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// embedBatchOnce 发起单批 /embeddings 请求，并按上游返回的 index 还原与输入一一对应的向量顺序。
// 若上游不识别 dimensions 参数返回 HTTP 400，会自动去掉 dimensions 重试一次以兼容 Ollama / 老版 BGE 等服务。
func (c *Client) embedBatchOnce(ctx context.Context, baseURL, apiKey, model string, dimensions int, batch []string, dropDim *atomic.Bool) ([][]float32, error) {
	if dropDim != nil && dropDim.Load() {
		dimensions = 0
	}
	embedCtx, cancel := context.WithTimeout(ctx, embedTimeout)
	defer cancel()

	var parsed embedResponse
	reqBody := embedBatchRequest{
		Model:      model,
		Input:      batch,
		Dimensions: dimensions,
	}
	err := c.postJSON(embedCtx, baseURL, apiKey, "/embeddings", reqBody, &parsed)
	var httpErr *HTTPStatusError
	if err != nil && dimensions > 0 && errors.As(err, &httpErr) && httpErr.Code == http.StatusBadRequest {
		if dropDim != nil {
			dropDim.Store(true)
		}
		parsed = embedResponse{}
		reqBody.Dimensions = 0
		err = c.postJSON(embedCtx, baseURL, apiKey, "/embeddings", reqBody, &parsed)
	}
	if err != nil {
		return nil, err
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return nil, errors.New(parsed.Error.Message)
	}
	if len(parsed.Data) != len(batch) {
		return nil, fmt.Errorf("Embedding 批量返回条数不匹配: expected=%d actual=%d", len(batch), len(parsed.Data))
	}

	out := make([][]float32, len(batch))
	for i, item := range parsed.Data {
		idx := item.Index
		if idx < 0 || idx >= len(batch) || out[idx] != nil {
			idx = i
		}
		if len(item.Embedding) == 0 {
			return nil, fmt.Errorf("Embedding 第 %d 条未返回向量数据", idx)
		}
		out[idx] = item.Embedding
	}
	return out, nil
}

// Embed 将单条文本转换为浮点向量，复用 EmbedBatch 统一走批量协议与错误分类。
func (c *Client) Embed(ctx context.Context, cfg RuntimeConfig, text string) ([]float32, error) {
	vecs, err := c.EmbedBatch(ctx, cfg, []string{text})
	if err != nil {
		return nil, err
	}
	if len(vecs) == 0 || len(vecs[0]) == 0 {
		return nil, errors.New("Embedding 接口未返回向量数据")
	}
	return vecs[0], nil
}

// truncateLogSample 按字符数截断日志样本，避免异常上游响应过长或把中文 UTF-8 截断成乱码。
func truncateLogSample(s string, maxRunes int) string {
	rs := []rune(s)
	if len(rs) <= maxRunes {
		return s
	}
	return string(rs[:maxRunes]) + "..."
}
