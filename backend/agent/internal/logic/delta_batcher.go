package logic

import (
	"strings"
	"time"
)

const (
	// 流式 delta 合并缓冲阈值：首个 token 立即下发（0ms 延迟），后续按 40ms 或 32 字节合并推送
	deltaFlushInterval = 40 * time.Millisecond
	deltaFlushBytes    = 32
)

// deltaBatcher 在单协程流式回调内合并细碎的 LLM delta，降低 gRPC Send 与网关 SSE Marshal/Flush 次数。
// 首个非空 delta 立即发送以保证首字零额外延迟，后续按 interval 或 maxBytes 阈值合并发送。
type deltaBatcher struct {
	interval  time.Duration
	maxBytes  int
	send      func(string) error
	buf       strings.Builder
	lastFlush time.Time
	sentFirst bool
}

func newDeltaBatcher(interval time.Duration, maxBytes int, send func(string) error) *deltaBatcher {
	return &deltaBatcher{
		interval: interval,
		maxBytes: maxBytes,
		send:     send,
	}
}

func (b *deltaBatcher) Push(delta string) error {
	if delta == "" {
		return nil
	}
	b.buf.WriteString(delta)
	if !b.sentFirst || b.buf.Len() >= b.maxBytes || time.Since(b.lastFlush) >= b.interval {
		return b.Flush()
	}
	return nil
}

func (b *deltaBatcher) Flush() error {
	if b.buf.Len() == 0 {
		return nil
	}
	chunk := b.buf.String()
	b.buf.Reset()
	b.sentFirst = true
	b.lastFlush = time.Now()
	return b.send(chunk)
}
