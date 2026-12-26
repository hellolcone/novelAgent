package svc

import (
	"time"

	"github.com/zeromicro/go-zero/core/stores/redis"

	"novelagent/common/pg"
	"novelagent/common/rpcauth"
	"novelagent/user/internal/service/captchasvc"
	"novelagent/user/internal/config"
	"novelagent/user/internal/repo"
	"novelagent/user/internal/service/tokensvc"
)

type ServiceContext struct {
	Config  config.Config
	Repo    *repo.Repos
	Redis   *redis.Redis
	Tokens  *tokensvc.Service
	Captcha *captchasvc.Service
}

func NewServiceContext(c config.Config) *ServiceContext {
	rpcauth.MustValidateSecret(c.InternalToken)

	db, err := pg.New(c.Postgres)
	if err != nil {
		panic(err)
	}
	rds := redis.MustNewRedis(c.Cache)
	return &ServiceContext{
		Config: c,
		Repo:   repo.New(db),
		Redis:  rds,
		Tokens: &tokensvc.Service{
			Redis:   rds,
			IdleTTL: time.Duration(c.Token.IdleExpireSeconds) * time.Second,
			MaxTTL:  time.Duration(c.Token.MaxExpireSeconds) * time.Second,
		},
		Captcha: &captchasvc.Service{
			Redis: rds,
		},
	}
}
