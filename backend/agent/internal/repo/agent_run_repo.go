package repo

import (
	"context"

	"novelagent/agent/internal/model"
	"novelagent/agent/internal/query"
)

// AgentRunRepo 封装 agent_runs 与 agent_run_steps 表的数据访问。
type AgentRunRepo struct {
	q *query.Query
}

func (r *AgentRunRepo) runDo(ctx context.Context) query.IAgentRunDo {
	return r.q.AgentRun.WithContext(ctx)
}

func (r *AgentRunRepo) stepDo(ctx context.Context) query.IAgentRunStepDo {
	return r.q.AgentRunStep.WithContext(ctx)
}

// CreateRun 创建 Agent 运行记录。
func (r *AgentRunRepo) CreateRun(ctx context.Context, run *model.AgentRun) error {
	return r.runDo(ctx).Create(run)
}

// UpdateRunStatus 更新指定运行记录的状态与更新时间。
func (r *AgentRunRepo) UpdateRunStatus(ctx context.Context, runID int64, status string) error {
	ar := r.q.AgentRun
	_, err := r.runDo(ctx).
		Where(ar.ID.Eq(runID)).
		UpdateSimple(ar.Status.Value(status))
	return err
}

// CreateStep 持久化单个协作角色的步骤产出。
func (r *AgentRunRepo) CreateStep(ctx context.Context, step *model.AgentRunStep) error {
	return r.stepDo(ctx).Create(step)
}
