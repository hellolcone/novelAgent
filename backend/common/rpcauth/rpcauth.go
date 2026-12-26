// Package rpcauth 提供微服务间 gRPC 内部调用的 HMAC-SHA256 短效签名鉴权拦截器，
// 同时覆盖 Unary（普通 RPC）与 Stream（流式 RPC，如 RunAgent）。
//
// 工作机制：
//   - 客户端每次发起 RPC 时，使用共享密钥对 "method|unix_timestamp" 计算 HMAC-SHA256 签名，
//     仅通过 gRPC metadata 传递时间戳与签名（不在线路上传输原始密钥）。
//   - 服务端校验时间窗（默认 ±30 秒防重放）并使用常量时间比对签名，不合法一律拒绝。
package rpcauth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	"novelagent/common/errx"
)

const (
	metaTimestampKey = "x-internal-ts"
	metaSignatureKey = "x-internal-sig"
	maxClockSkewSec  = 30
	// MinSecretLength 要求内部 RPC 共享密钥至少 16 个字符。
	MinSecretLength = 16
)

// ValidateSecret 校验内部 gRPC HMAC 共享密钥非空、长度达标且非示例占位符。
func ValidateSecret(secret string) error {
	s := strings.TrimSpace(secret)
	if s == "" {
		return errors.New("rpcauth: InternalToken is empty")
	}
	if len(s) < MinSecretLength || strings.HasPrefix(s, "<CHANGE_TO_") {
		return fmt.Errorf("rpcauth: InternalToken is too short (min %d) or still using placeholder", MinSecretLength)
	}
	return nil
}

// MustValidateSecret 用于服务启动阶段强校验 InternalToken，不合法直接 panic 阻止带病启动。
func MustValidateSecret(secret string) {
	if err := ValidateSecret(secret); err != nil {
		panic(fmt.Sprintf("invalid InternalToken configuration: %v", err))
	}
}

func sign(secret, method, ts string) string {
	mac := hmac.New(sha256.New, []byte(strings.TrimSpace(secret)))
	mac.Write([]byte(method))
	mac.Write([]byte("|"))
	mac.Write([]byte(ts))
	return hex.EncodeToString(mac.Sum(nil))
}

func attachAuthMetadata(ctx context.Context, secret, method string) context.Context {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	sig := sign(secret, method, ts)
	// 覆盖而非追加，避免复用同一 outgoing ctx 调用多个 RPC 时接收端读到索引 0 的旧签名
	md, _ := metadata.FromOutgoingContext(ctx)
	md = md.Copy()
	md.Set(metaTimestampKey, ts)
	md.Set(metaSignatureKey, sig)
	return metadata.NewOutgoingContext(ctx, md)
}

func isExemptMethod(fullMethod string) bool {
	return strings.HasPrefix(fullMethod, "/grpc.health.v1.Health/") ||
		strings.HasPrefix(fullMethod, "/grpc.reflection.")
}

func verifyIncoming(ctx context.Context, secret, fullMethod string) error {
	if isExemptMethod(fullMethod) {
		return nil
	}
	trimmedSecret := strings.TrimSpace(secret)
	if trimmedSecret == "" {
		logx.WithContext(ctx).Errorf("rpcauth 内部 gRPC 签名校验失败 method=%s reason=empty_secret", fullMethod)
		return errx.ErrInternal
	}
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		logx.WithContext(ctx).Errorf("rpcauth 内部 gRPC 签名校验失败 method=%s reason=missing_metadata", fullMethod)
		return errx.ErrInternal
	}
	tsVals := md.Get(metaTimestampKey)
	sigVals := md.Get(metaSignatureKey)
	if len(tsVals) == 0 || len(sigVals) == 0 {
		logx.WithContext(ctx).Errorf("rpcauth 内部 gRPC 签名校验失败 method=%s reason=missing_headers", fullMethod)
		return errx.ErrInternal
	}

	tsInt, err := strconv.ParseInt(tsVals[0], 10, 64)
	if err != nil {
		logx.WithContext(ctx).Errorf("rpcauth 内部 gRPC 签名校验失败 method=%s reason=invalid_timestamp", fullMethod)
		return errx.ErrInternal
	}
	skewSec := time.Now().Unix() - tsInt
	if math.Abs(float64(skewSec)) > maxClockSkewSec {
		logx.WithContext(ctx).Errorf("rpcauth 内部 gRPC 签名校验失败 method=%s reason=clock_skew skew_sec=%d", fullMethod, skewSec)
		return errx.ErrInternal
	}

	expected := sign(trimmedSecret, fullMethod, tsVals[0])
	if !hmac.Equal([]byte(expected), []byte(sigVals[0])) {
		logx.WithContext(ctx).Errorf("rpcauth 内部 gRPC 签名校验失败 method=%s reason=signature_mismatch", fullMethod)
		return errx.ErrInternal
	}
	return nil
}

// UnaryClientInterceptor 为普通 RPC 请求附加 HMAC 内部鉴权签名。
func UnaryClientInterceptor(secret string) grpc.UnaryClientInterceptor {
	trimmed := strings.TrimSpace(secret)
	return func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		ctx = attachAuthMetadata(ctx, trimmed, method)
		return invoker(ctx, method, req, reply, cc, opts...)
	}
}

// StreamClientInterceptor 为流式 RPC 请求（如 RunAgent）附加 HMAC 内部鉴权签名。
func StreamClientInterceptor(secret string) grpc.StreamClientInterceptor {
	trimmed := strings.TrimSpace(secret)
	return func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
		ctx = attachAuthMetadata(ctx, trimmed, method)
		return streamer(ctx, desc, cc, method, opts...)
	}
}

// UnaryServerInterceptor 校验普通 RPC 请求的 HMAC 内部鉴权签名。
func UnaryServerInterceptor(secret string) grpc.UnaryServerInterceptor {
	trimmed := strings.TrimSpace(secret)
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if err := verifyIncoming(ctx, trimmed, info.FullMethod); err != nil {
			return nil, err
		}
		return handler(ctx, req)
	}
}

// StreamServerInterceptor 校验流式 RPC 请求（如 RunAgent）的 HMAC 内部鉴权签名。
func StreamServerInterceptor(secret string) grpc.StreamServerInterceptor {
	trimmed := strings.TrimSpace(secret)
	return func(srv any, ss grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
		if err := verifyIncoming(ss.Context(), trimmed, info.FullMethod); err != nil {
			return err
		}
		return handler(srv, ss)
	}
}
