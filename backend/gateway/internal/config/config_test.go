package config

import (
	"path/filepath"
	"testing"

	"github.com/zeromicro/go-zero/core/conf"
)

func TestLoadGatewayExampleConfig_PublicRateLimit(t *testing.T) {
	var c Config
	if err := conf.Load(filepath.Join("..", "..", "etc", "gateway.example.yaml"), &c); err != nil {
		t.Fatalf("failed to load gateway.example.yaml: %v", err)
	}
	if c.Timeout <= c.UserRpc.Timeout || c.Timeout <= c.AgentRpc.Timeout {
		t.Fatalf("HTTP route Timeout (%d) must exceed RPC client timeouts (user=%d, agent=%d)",
			c.Timeout, c.UserRpc.Timeout, c.AgentRpc.Timeout)
	}
	if c.PublicRateLimit.DefaultLimit != 30 || c.PublicRateLimit.DefaultWindowSeconds != 60 {
		t.Fatalf("unexpected default rate limit: %+v", c.PublicRateLimit)
	}
	wantRoutes := map[string]RouteRateLimitConf{
		"GET /api/auth/captcha":   {Limit: 30, WindowSeconds: 60},
		"POST /api/auth/login":    {Limit: 15, WindowSeconds: 60},
		"POST /api/auth/register": {Limit: 20, WindowSeconds: 900},
		"POST /api/auth/logout":   {Limit: 30, WindowSeconds: 60},
	}
	for k, want := range wantRoutes {
		got, ok := c.PublicRateLimit.Routes[k]
		if !ok {
			t.Fatalf("missing route %q in PublicRateLimit.Routes: %+v", k, c.PublicRateLimit.Routes)
		}
		if got != want {
			t.Fatalf("route %q = %+v, want %+v", k, got, want)
		}
	}
}
