package svc

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// ClientIPExtractor 根据可信反向代理网段列表安全提取客户端真实 IP：
//   - 未配置可信代理或直连来源不在白名单内时，直接使用 r.RemoteAddr，完全忽略客户端伪造的 X-Forwarded-For；
//   - 来源命中可信代理时，从 X-Forwarded-For 由右向左选取第一个非可信代理 IP（防止客户端在最左侧伪造假 IP）。
type ClientIPExtractor struct {
	trusted []netip.Prefix
}

// NewClientIPExtractor 解析可信代理列表（支持 CIDR 如 "10.0.0.0/8" 或单 IP 如 "127.0.0.1" / "::1"）。
func NewClientIPExtractor(cidrs []string) (*ClientIPExtractor, error) {
	prefixes := make([]netip.Prefix, 0, len(cidrs))
	for _, raw := range cidrs {
		item := strings.TrimSpace(raw)
		if item == "" {
			continue
		}
		if strings.Contains(item, "/") {
			p, err := netip.ParsePrefix(item)
			if err != nil {
				return nil, fmt.Errorf("invalid trusted proxy CIDR %q: %w", item, err)
			}
			prefixes = append(prefixes, p.Masked())
			continue
		}
		addr, err := netip.ParseAddr(item)
		if err != nil {
			return nil, fmt.Errorf("invalid trusted proxy IP %q: %w", item, err)
		}
		addr = addr.Unmap()
		prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return &ClientIPExtractor{trusted: prefixes}, nil
}

// MustNewClientIPExtractor 在网关启动阶段解析可信代理配置，配置非法时直接 panic 阻止带病启动。
func MustNewClientIPExtractor(cidrs []string) *ClientIPExtractor {
	ex, err := NewClientIPExtractor(cidrs)
	if err != nil {
		panic(fmt.Sprintf("invalid TrustedProxies configuration: %v", err))
	}
	return ex
}

func (e *ClientIPExtractor) isTrusted(addr netip.Addr) bool {
	if e == nil || len(e.trusted) == 0 || !addr.IsValid() {
		return false
	}
	unmapped := addr.Unmap()
	for _, p := range e.trusted {
		if p.Contains(unmapped) {
			return true
		}
	}
	return false
}

// IsTrustedPeer 判断直连 TCP 对端是否位于可信反向代理白名单内；
// 仅当对端为可信代理时，才允许信任 X-Forwarded-For / X-Forwarded-Proto 等代理转发头。
func (e *ClientIPExtractor) IsTrustedPeer(r *http.Request) bool {
	if e == nil || r == nil {
		return false
	}
	peerAddr, ok := parseAddr(stripPort(r.RemoteAddr))
	return ok && e.isTrusted(peerAddr)
}

// Extract 从 HTTP 请求中提取不可伪造的客户端 IP。
func (e *ClientIPExtractor) Extract(r *http.Request) string {
	if r == nil {
		return ""
	}
	peerRaw := stripPort(r.RemoteAddr)
	peerAddr, peerOK := parseAddr(peerRaw)

	// 未配置可信代理或直连对端不在白名单内：忽略所有代理头，直接返回 TCP 对端 IP
	if !peerOK || !e.isTrusted(peerAddr) {
		if peerOK {
			return peerAddr.String()
		}
		return peerRaw
	}

	// 来源为可信代理：读取全部 X-Forwarded-For 头（兼容代理追加多行头的场景），
	// 从最后一行最右侧向左寻找第一个非可信代理 IP。
	if xffValues := r.Header.Values("X-Forwarded-For"); len(xffValues) > 0 {
		var leftmostValid netip.Addr
		invalidHit := false
		for h := len(xffValues) - 1; h >= 0 && !invalidHit; h-- {
			parts := strings.Split(xffValues[h], ",")
			for i := len(parts) - 1; i >= 0; i-- {
				addr, ok := parseAddr(stripPort(parts[i]))
				if !ok {
					// 遇到非法伪造片段立即停止继续向左信任
					invalidHit = true
					break
				}
				leftmostValid = addr
				if !e.isTrusted(addr) {
					return addr.String()
				}
			}
		}
		if leftmostValid.IsValid() {
			return leftmostValid.String()
		}
		// 请求已携带 X-Forwarded-For 但无法解析时直接回退 peerAddr，不再降级信任客户端可伪造的 X-Real-IP
		return peerAddr.String()
	}

	// 若未携带 X-Forwarded-For，兼容单层 Nginx 常见的 X-Real-IP
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		if addr, ok := parseAddr(stripPort(xri)); ok {
			return addr.String()
		}
	}

	return peerAddr.String()
}

func stripPort(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(s); err == nil && host != "" {
		return strings.TrimSpace(host)
	}
	return strings.Trim(s, "[]")
}

func parseAddr(raw string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}
