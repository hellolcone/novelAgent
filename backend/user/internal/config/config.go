package config

import (
	"github.com/zeromicro/go-zero/core/stores/redis"
	"github.com/zeromicro/go-zero/zrpc"

	"novelagent/common/pg"
)

type Config struct {
	zrpc.RpcServerConf
	Postgres pg.Config
	Cache    redis.RedisConf
	Token struct {
		IdleExpireSeconds int64
		MaxExpireSeconds  int64
	}
	InternalToken string
}
