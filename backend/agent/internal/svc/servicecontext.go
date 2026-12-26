package svc

import (
	"time"

	"github.com/zeromicro/go-zero/core/stores/redis"

	"novelagent/agent/internal/config"
	"novelagent/agent/internal/llm"
	"novelagent/agent/internal/memorysync"
	"novelagent/agent/internal/repo"
	"novelagent/agent/internal/service/llmconfig"
	"novelagent/agent/internal/service/memory"
	"novelagent/agent/internal/service/pipeline"
	"novelagent/common/cryptox"
	"novelagent/common/pg"
	"novelagent/common/rpcauth"
)

// ServiceContext 保存 agent.rpc 进程启动时初始化的全局共享依赖。
type ServiceContext struct {
	Config     config.Config
	Repo       *repo.Repos
	Redis      *redis.Redis
	LLM        *llm.Client
	LLMConfig  *llmconfig.Service
	Memory     *memory.Service
	Pipeline   *pipeline.Service
	MemorySync *memorysync.Syncer
}

// NewServiceContext 初始化数据库连接池、仓库层、Redis 客户端、LLM 客户端、核心领域服务以及分片记忆同步器。
func NewServiceContext(c config.Config) *ServiceContext {
	cipher := cryptox.MustNewCipher(c.Crypto.Secret)
	rpcauth.MustValidateSecret(c.InternalToken)

	db, err := pg.New(c.Postgres)
	if err != nil {
		panic(err)
	}
	repos := repo.New(db)
	rds := redis.MustNewRedis(c.Cache)
	llmIdleTimeout := time.Duration(c.LLM.TimeoutSeconds) * time.Second
	llmCli := llm.NewClient(llmIdleTimeout, c.LLM.AllowedPrivateHosts...)

	llmCfgSvc := llmconfig.New(repos.LLMConfig, rds, cipher)
	memSvc := memory.New(repos, llmCli, llmCfgSvc)
	pipelineSvc := pipeline.New(repos.PipelineNode, repos.PipelinePreset)

	stopTimeout := time.Duration(c.MemorySync.StopTimeoutSeconds) * time.Second
	return &ServiceContext{
		Config:     c,
		Repo:       repos,
		Redis:      rds,
		LLM:        llmCli,
		LLMConfig:  llmCfgSvc,
		Memory:     memSvc,
		Pipeline:   pipelineSvc,
		MemorySync: memorysync.New(c.MemorySync.Workers, stopTimeout, memSvc.SyncHandler()),
	}
}
