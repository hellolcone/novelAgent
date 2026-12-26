package config

import (
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/zrpc"

	"novelagent/common/pg"
)

type OpenAIConf struct {
	TimeoutSeconds      int      `json:",default=120"`
	AllowedPrivateHosts []string `json:",optional"` // 允许访问的内网主机/IP/CIDR 白名单（如本地 Ollama 填 127.0.0.1 / localhost；默认空则拦截所有内网）
}

type CryptoConf struct {
	Secret string `json:",optional"`
}

// MemorySyncConf 控制章节长期记忆后台同步 worker 池并发度与优雅退出等待时长。
type MemorySyncConf struct {
	Workers            int `json:",default=4"`
	StopTimeoutSeconds int `json:",default=15"`
}

type Config struct {
	zrpc.RpcServerConf
	Postgres      pg.Config
	Cache         redis.RedisConf
	LLM           OpenAIConf     `json:",optional"`
	Crypto        CryptoConf     `json:",optional"`
	MemorySync    MemorySyncConf `json:",optional"`
	InternalToken string
}
