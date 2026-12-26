package config

import (
	"testing"

	"github.com/zeromicro/go-zero/core/conf"
)

func TestLoadExampleConfig(t *testing.T) {
	var c Config
	if err := conf.Load("../../etc/agent.example.yaml", &c); err != nil {
		t.Fatalf("failed to load agent.example.yaml: %v", err)
	}
	if c.Timeout != 10000 {
		t.Fatalf("expected Timeout=10000, got %d", c.Timeout)
	}
	if c.MemorySync.Workers != 4 {
		t.Fatalf("expected MemorySync.Workers=4, got %d", c.MemorySync.Workers)
	}
}
