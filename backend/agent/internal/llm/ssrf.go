package llm

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

var (
	// ErrPrivateAddressBlocked 表示用户配置的 BaseURL 解析到了本机/内网/云元数据等受限地址，已被 SSRF 防护拦截。
	ErrPrivateAddressBlocked = errors.New("LLM 目标地址属于受限内网网段，已拒绝访问")
	// ErrRedirectBlocked 表示上游返回 HTTP 3xx 重定向，为防止重定向跳入内网而被拒绝。
	ErrRedirectBlocked = errors.New("LLM 接口不允许 HTTP 重定向")
)

var blockedPrefixes = []netip.Prefix{
	// 0.0.0.0/8 本网络保留段（IsUnspecified 仅覆盖 0.0.0.0）
	netip.MustParsePrefix("0.0.0.0/8"),
	// 100.64.0.0/10 共享地址空间（CGNAT），同时覆盖阿里云元数据服务 100.100.100.200
	netip.MustParsePrefix("100.64.0.0/10"),
	// 198.18.0.0/15 基准测试专用私网段
	netip.MustParsePrefix("198.18.0.0/15"),
	// 240.0.0.0/4 保留段（含 255.255.255.255/32 广播地址）
	netip.MustParsePrefix("240.0.0.0/4"),
	// NAT64 过渡网段（RFC 6052 / RFC 8215），防止经 IPv6 映射绕过内网/元数据检测
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	// IPv4 翻译地址与已废弃 IPv6 站点本地地址
	netip.MustParsePrefix("::ffff:0:0:0/96"),
	netip.MustParsePrefix("fec0::/10"),
}

// isBlockedIP 判断目标 IP 是否属于禁止对外网用户开放的受限地址（本机、私网、链路本地/云元数据、NAT64、广播等）。
func isBlockedIP(addr netip.Addr) bool {
	if !addr.IsValid() || addr.Zone() != "" {
		return true
	}
	ip := addr.Unmap()
	if ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified() {
		return true
	}
	for _, p := range blockedPrefixes {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

type privateAllowlist struct {
	hosts    map[string]struct{}
	prefixes []netip.Prefix
}

func newPrivateAllowlist(entries []string) privateAllowlist {
	al := privateAllowlist{
		hosts: make(map[string]struct{}),
	}
	for _, raw := range entries {
		item := strings.TrimSpace(raw)
		if item == "" {
			continue
		}
		if strings.Contains(item, "/") {
			if p, err := netip.ParsePrefix(item); err == nil {
				al.prefixes = append(al.prefixes, p.Masked())
				continue
			}
		}
		if addr, err := netip.ParseAddr(strings.Trim(item, "[]")); err == nil {
			u := addr.Unmap()
			al.prefixes = append(al.prefixes, netip.PrefixFrom(u, u.BitLen()))
			continue
		}
		al.hosts[strings.ToLower(item)] = struct{}{}
	}
	return al
}

func (a privateAllowlist) allowsHost(host string) bool {
	if len(a.hosts) == 0 {
		return false
	}
	_, ok := a.hosts[strings.ToLower(strings.TrimSpace(host))]
	return ok
}

func (a privateAllowlist) allowsIP(addr netip.Addr) bool {
	if len(a.prefixes) == 0 || !addr.IsValid() {
		return false
	}
	u := addr.Unmap()
	for _, p := range a.prefixes {
		if p.Contains(u) {
			return true
		}
	}
	return false
}

// newSafeDialContext 返回带 SSRF 防护的自定义拨号函数：
//  1. 建连前先解析目标域名对应的真实 IP，逐一校验禁止访问本机/内网/云元数据网段（除非命中配置白名单）；
//  2. 校验通过后直接拨号已校验的 IP，避免二次 DNS 解析导致的 DNS Rebinding 绕过。
func newSafeDialContext(dialer *net.Dialer, allowedPrivateHosts []string) func(ctx context.Context, network, addr string) (net.Conn, error) {
	allow := newPrivateAllowlist(allowedPrivateHosts)
	resolver := net.DefaultResolver

	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}

		// 若显式命中白名单主机名（如本地 Ollama 的 localhost），直接放行拨号
		if allow.allowsHost(host) {
			return dialer.DialContext(ctx, network, addr)
		}

		var ips []netip.Addr
		if literalIP, parseErr := netip.ParseAddr(strings.Trim(host, "[]")); parseErr == nil {
			ips = []netip.Addr{literalIP.Unmap()}
		} else {
			resolved, lookupErr := resolver.LookupNetIP(ctx, "ip", host)
			if lookupErr != nil {
				return nil, lookupErr
			}
			ips = resolved
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("无法解析目标主机: %s", host)
		}

		safeIPs := make([]netip.Addr, 0, len(ips))
		for _, ip := range ips {
			u := ip.Unmap()
			if isBlockedIP(u) && !allow.allowsIP(u) {
				return nil, fmt.Errorf("%w: %s (%s)", ErrPrivateAddressBlocked, host, u.String())
			}
			safeIPs = append(safeIPs, u)
		}

		var lastErr error
		for _, ip := range safeIPs {
			conn, dialErr := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		return nil, lastErr
	}
}

// rejectRedirect 禁止 HTTP Client 自动跟随 3xx 重定向，防止先过公网校验再 302 跳转内网。
func rejectRedirect(_ *http.Request, _ []*http.Request) error {
	return ErrRedirectBlocked
}
