// Package ctxdata 用于在 HTTP 请求上下文（context.Context）与 gRPC 元数据（metadata）之间
// 透传当前请求的身份与环境信息（用户 ID、客户端真实 IP）。
package ctxdata

import (
	"context"
	"strings"

	"google.golang.org/grpc/metadata"
)

// 私有空结构体作为 context Key，避免与其他包的 Key 冲突。
type key struct{}
type clientIPKey struct{}

// gRPC 跨服务传递元数据使用的 header 键名。
const (
	MetaClientIP = "x-client-ip"
)

// WithClientIP 去除首尾空格后，将客户端 IP 写入 HTTP context。
func WithClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, clientIPKey{}, strings.TrimSpace(ip))
}

// ClientIP 从 HTTP context 读取客户端 IP，不存在时返回空串。
func ClientIP(ctx context.Context) string {
	ip, _ := ctx.Value(clientIPKey{}).(string)
	return ip
}

// setOutgoingMeta 复制并更新 outgoing gRPC metadata，避免污染共享 map。
func setOutgoingMeta(ctx context.Context, k, v string) context.Context {
	md, _ := metadata.FromOutgoingContext(ctx)
	md = md.Copy()
	md.Set(k, v)
	return metadata.NewOutgoingContext(ctx, md)
}

// OutgoingClientIPCtx 若 context 中存在客户端 IP，则将其附加到出站 gRPC metadata。
func OutgoingClientIPCtx(ctx context.Context) context.Context {
	ip := ClientIP(ctx)
	if ip == "" {
		return ctx
	}
	return setOutgoingMeta(ctx, MetaClientIP, ip)
}

// ClientIPFromIncoming 在 RPC 服务端从入站 gRPC metadata 读取客户端 IP，不存在时返回空串。
func ClientIPFromIncoming(ctx context.Context) string {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return ""
	}
	vs := md.Get(MetaClientIP)
	if len(vs) == 0 {
		return ""
	}
	return strings.TrimSpace(vs[0])
}

// WithUserID 将已鉴权的用户 ID 写入 HTTP context。
func WithUserID(ctx context.Context, uid int64) context.Context {
	return context.WithValue(ctx, key{}, uid)
}

// UserID 从 HTTP context 读取已鉴权的用户 ID，不存在时返回 0。
func UserID(ctx context.Context) int64 {
	uid, _ := ctx.Value(key{}).(int64)
	return uid
}
