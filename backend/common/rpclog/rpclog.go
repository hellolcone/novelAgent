package rpclog

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/timex"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

const (
	// defaultSlowThreshold 默认慢调用阈值：超过 500ms 的 RPC 以 Slowf 记录。
	defaultSlowThreshold = 500 * time.Millisecond
	// defaultMaxFieldRunes 单个字符串字段最多保留的字符（rune）数，超出截断并附原始字节数。
	defaultMaxFieldRunes = 120
	// defaultMaxListItems repeated 列表最多输出的元素个数，超出以 ...(+N) 省略。
	defaultMaxListItems = 8
	// defaultMaxTotalBytes 单条请求日志摘要的总字节上限，达到即停止遍历后续字段。
	defaultMaxTotalBytes = 1024
	// redactedValue 敏感字段（password / api_key / token / secret 等）脱敏占位符。
	redactedValue = "[REDACTED]"
)

var sensitiveFieldKeywords = [...]string{
	"password", "api_key", "apikey", "token", "secret", "authorization",
}

// UnaryServerInterceptor 返回统一的一元 gRPC 日志拦截器：
// 记录请求耗时、客户端地址、方法名及脱敏截断后的请求摘要，底层沿用 go-zero logx。
func UnaryServerInterceptor(slowThreshold time.Duration) grpc.UnaryServerInterceptor {
	if slowThreshold <= 0 {
		slowThreshold = defaultSlowThreshold
	}
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		start := timex.Now()
		resp, err := handler(ctx, req)

		duration := timex.Since(start)
		var addr string
		if client, ok := peer.FromContext(ctx); ok && client.Addr != nil {
			addr = client.Addr.String()
		}

		logger := logx.WithContext(ctx).WithDuration(duration)
		code := status.Code(err)
		summary := FormatRequest(req)
		if err != nil {
			if duration > slowThreshold {
				logger.Slowf("[RPC] slowcall - %s - %s - code=%s - %s - err=%v", addr, info.FullMethod, code, summary, err)
			} else if isServerErrCode(code) {
				logger.Errorf("%s - %s - code=%s - %s - err=%v", addr, info.FullMethod, code, summary, err)
			} else {
				logger.Infof("%s - %s - code=%s - %s", addr, info.FullMethod, code, summary)
			}
		} else if duration > slowThreshold {
			logger.Slowf("[RPC] slowcall - %s - %s - code=%s - %s", addr, info.FullMethod, code, summary)
		} else {
			logger.Infof("%s - %s - code=%s - %s", addr, info.FullMethod, code, summary)
		}
		return resp, err
	}
}

func isServerErrCode(code codes.Code) bool {
	switch code {
	case codes.Unknown, codes.Internal, codes.Unavailable, codes.DataLoss, codes.DeadlineExceeded:
		return true
	default:
		return false
	}
}

// FormatRequest 将 gRPC 请求转为单行、已脱敏且长度受控的摘要字符串。
func FormatRequest(req any) string {
	msg, ok := req.(proto.Message)
	if !ok {
		return "{}"
	}
	var b strings.Builder
	b.Grow(256)
	writeMessage(&b, msg.ProtoReflect(), 0)
	return b.String()
}

// writeMessage 遍历 Protobuf 消息的非空字段并写入 Builder；超总长度上限时提前截断。
func writeMessage(b *strings.Builder, m protoreflect.Message, depth int) {
	b.WriteByte('{')
	first, truncated := true, false

	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		if b.Len() >= defaultMaxTotalBytes {
			truncated = true
			return false
		}
		if !first {
			b.WriteString(", ")
		}
		first = false

		name := string(fd.Name())
		b.WriteString(name)
		b.WriteByte('=')
		sensitive := isSensitiveField(name)

		switch {
		case fd.IsList():
			writeList(b, fd, v.List(), sensitive, depth)
		case fd.IsMap():
			fmt.Fprintf(b, "<map len=%d>", v.Map().Len())
		default:
			writeValue(b, fd, v, sensitive, depth)
		}
		return true
	})

	if truncated {
		b.WriteString(", ...")
	}
	b.WriteByte('}')
}

// writeList 格式化 repeated 列表字段，最多输出前 defaultMaxListItems 个元素。
func writeList(b *strings.Builder, fd protoreflect.FieldDescriptor, list protoreflect.List, sensitive bool, depth int) {
	b.WriteByte('[')
	limit := min(list.Len(), defaultMaxListItems)
	for i := 0; i < limit && b.Len() < defaultMaxTotalBytes; i++ {
		if i > 0 {
			b.WriteString(", ")
		}
		writeValue(b, fd, list.Get(i), sensitive, depth)
	}
	if list.Len() > limit {
		fmt.Fprintf(b, ", ...(+%d)", list.Len()-limit)
	}
	b.WriteByte(']')
}

// writeValue 按字段类型输出单个值：字符串做脱敏与 O(1) 截断，嵌套消息最多展开 1 层，其余标量直接打印。
func writeValue(b *strings.Builder, fd protoreflect.FieldDescriptor, v protoreflect.Value, sensitive bool, depth int) {
	switch fd.Kind() {
	case protoreflect.StringKind:
		b.WriteByte('"')
		if sensitive {
			b.WriteString(redactedValue)
		} else {
			writeTruncated(b, v.String(), defaultMaxFieldRunes)
		}
		b.WriteByte('"')
	case protoreflect.BytesKind:
		if sensitive {
			b.WriteString(redactedValue)
		} else {
			fmt.Fprintf(b, "<bytes len=%d>", len(v.Bytes()))
		}
	case protoreflect.MessageKind, protoreflect.GroupKind:
		if sensitive {
			b.WriteString(redactedValue)
		} else if depth >= 1 {
			b.WriteString("{...}")
		} else {
			writeMessage(b, v.Message(), depth+1)
		}
	default:
		fmt.Fprint(b, v.Interface())
	}
}

// writeTruncated 以 O(maxRunes) 复杂度截取字符串前缀（不分配 []rune），并将换行/制表符压平为空格。
func writeTruncated(b *strings.Builder, s string, maxRunes int) {
	for i, n := 0, 0; i < len(s); n++ {
		if n >= maxRunes {
			fmt.Fprintf(b, "...(len=%d)", len(s))
			return
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		switch r {
		case '\n', '\r', '\t':
			b.WriteByte(' ')
		case '"':
			b.WriteString(`\"`)
		default:
			b.WriteString(s[i : i+size])
		}
		i += size
	}
}

// isSensitiveField 判断字段名是否属于密钥/密码/令牌等敏感字段（仅对 string/bytes/message 生效，不误伤 max_tokens 等数值字段）。
func isSensitiveField(name string) bool {
	lower := strings.ToLower(name)
	for _, kw := range sensitiveFieldKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}
