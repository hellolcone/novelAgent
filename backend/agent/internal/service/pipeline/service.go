// Package pipeline 封装创作管道领域服务（内置 + 用户覆写节点与管道方案的合并、兜底、保护与事务编排），
// 对上层 RPC logic 隐藏多表/覆写规则细节，同时供 RunAgent 复用节点解析能力。
package pipeline

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"novelagent/agent/internal/model"
	"novelagent/agent/internal/repo"
	"novelagent/common/dberr"
	"novelagent/common/errx"
	"novelagent/common/strx"
)

const (
	ModePipeline   = "pipeline"
	ModeSupervisor = "supervisor"

	MaxNodesPerPreset = 5

	// 与 agent_schema.sql VARCHAR(N) 约束及网关 validate 规则对齐的字段长度上限
	maxNodeKeyRunes          = 64
	maxNodeNameRunes         = 100
	maxNodeEnNameRunes       = 64
	maxNodeShortDescRunes    = 255
	maxNodeModelRunes        = 100
	maxNodeSystemPromptRunes = 8000
	maxPresetNameRunes       = 64
	maxPresetDescRunes       = 255

	defaultCustomNodeSortOrder   int32 = 100
	defaultCustomPresetSortOrder int32 = 100
	defaultCustomNodeShortDesc         = "自定义创作流水线节点"
	defaultCustomPresetDesc            = "自定义多节点协作流水线"

	roleKeyPlanner = "planner"
	roleKeyWriter  = "writer"
	roleKeyEditor  = "editor"
	roleKeyCritic  = "critic"
)

var (
	defaultPipelineNodeKeys   = []string{roleKeyPlanner, roleKeyWriter, roleKeyEditor}
	defaultSupervisorNodeKeys = []string{roleKeyPlanner, roleKeyWriter, roleKeyCritic}
)

// UpsertNodeInput 为新增或覆写创作管道节点的领域入参。
type UpsertNodeInput struct {
	Key          string
	Name         string
	EnName       string
	ShortDesc    string
	SystemPrompt string
	Model        string
	SortOrder    int32
}

// PresetInput 为创建或更新写作管道方案的领域入参。
type PresetInput struct {
	Name        string
	Description string
	Mode        string
	NodeKeys    []string
}

// Service 聚合创作管道节点与方案的全部领域业务规则。
type Service struct {
	nodeRepo   *repo.PipelineNodeRepo
	presetRepo *repo.PipelinePresetRepo
}

// New 构造创作管道领域服务。
func New(nodeRepo *repo.PipelineNodeRepo, presetRepo *repo.PipelinePresetRepo) *Service {
	return &Service{
		nodeRepo:   nodeRepo,
		presetRepo: presetRepo,
	}
}

// ListNodes 合并返回系统内置节点（user_id=0）与当前用户覆写/自定义节点。
func (s *Service) ListNodes(ctx context.Context, userID int64) ([]model.PipelineNode, error) {
	if userID <= 0 {
		return nil, errx.ErrInvalidParam
	}
	rows, err := s.nodeRepo.ListByUserIDs(ctx, 0, userID)
	if err != nil {
		return nil, err
	}
	return MergeNodes(rows), nil
}

// ResolveNodes 供 RunAgent 使用：按协作模式与请求的 node_keys 解析实际参与执行的节点列表。
func (s *Service) ResolveNodes(ctx context.Context, userID int64, mode string, requestedKeys []string) ([]model.PipelineNode, error) {
	nodes, err := s.ListNodes(ctx, userID)
	if err != nil {
		return nil, err
	}

	byKey := make(map[string]model.PipelineNode, len(nodes))
	for _, n := range nodes {
		byKey[n.Key] = n
	}

	keys := requestedKeys
	if len(keys) == 0 {
		if mode == ModeSupervisor {
			keys = defaultSupervisorNodeKeys
		} else {
			keys = defaultPipelineNodeKeys
		}
	}

	result := make([]model.PipelineNode, 0, len(keys))
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if node, ok := byKey[k]; ok {
			result = append(result, node)
		}
	}
	if len(result) == 0 {
		// 兜底：若传入的 key 均不存在，使用内置 writer 节点
		if w, ok := byKey[roleKeyWriter]; ok {
			result = append(result, w)
		} else {
			result = append(result, model.PipelineNode{
				Key:          roleKeyWriter,
				Name:         "主力执笔人",
				SystemPrompt: "你是一位专业小说执笔人，请根据小说设定与用户指令进行创作。",
			})
		}
	}
	return result, nil
}

// UpsertNode 校验并清洗字段、补全内置/历史节点的展示字段默认值后，按 (user_id, key) 原子写入。
func (s *Service) UpsertNode(ctx context.Context, userID int64, in UpsertNodeInput) (*model.PipelineNode, error) {
	key := strings.TrimSpace(in.Key)
	name := strings.TrimSpace(in.Name)
	enName := strings.TrimSpace(in.EnName)
	shortDesc := strings.TrimSpace(in.ShortDesc)
	systemPrompt := strings.TrimSpace(in.SystemPrompt)
	modelName := strings.TrimSpace(in.Model)

	if userID <= 0 ||
		!strx.ValidText(key, maxNodeKeyRunes) ||
		!strx.ValidText(name, maxNodeNameRunes) ||
		!strx.WithinRunes(enName, maxNodeEnNameRunes) ||
		!strx.WithinRunes(shortDesc, maxNodeShortDescRunes) ||
		!strx.ValidText(systemPrompt, maxNodeSystemPromptRunes) ||
		!strx.WithinRunes(modelName, maxNodeModelRunes) {
		return nil, errx.ErrInvalidParam
	}

	now := time.Now()
	node := &model.PipelineNode{
		UserID:       userID,
		Key:          key,
		Name:         name,
		EnName:       enName,
		ShortDesc:    shortDesc,
		SystemPrompt: systemPrompt,
		Model:        modelName,
		SortOrder:    in.SortOrder,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	// 判断是否覆写系统内置节点（user_id=0），并确定参考基线（内置行优先，否则用户历史行）
	builtinNode, err := s.nodeRepo.FindByUserAndKey(ctx, 0, node.Key)
	if err != nil && !errors.Is(err, dberr.ErrNotFound) {
		return nil, err
	}
	node.Builtin = builtinNode != nil

	base := builtinNode
	if base == nil {
		base, err = s.nodeRepo.FindByUserAndKey(ctx, userID, node.Key)
		if err != nil && !errors.Is(err, dberr.ErrNotFound) {
			return nil, err
		}
	}

	// 三级兜底补全：本次传入 → 参考基线 → 系统默认值
	if base != nil {
		node.EnName = cmp.Or(node.EnName, base.EnName)
		node.ShortDesc = cmp.Or(node.ShortDesc, base.ShortDesc)
		if node.SortOrder <= 0 && base.SortOrder > 0 {
			node.SortOrder = base.SortOrder
		}
	}
	node.EnName = cmp.Or(node.EnName, node.Key)
	node.ShortDesc = cmp.Or(node.ShortDesc, defaultCustomNodeShortDesc)
	if node.SortOrder <= 0 {
		node.SortOrder = defaultCustomNodeSortOrder
	}

	if err := s.nodeRepo.Upsert(ctx, node); err != nil {
		return nil, err
	}
	return node, nil
}

// DeleteNode 校验目标非系统内置节点后，删除当前用户的自定义节点。
func (s *Service) DeleteNode(ctx context.Context, userID int64, key string) error {
	key = strings.TrimSpace(key)
	if userID <= 0 || !strx.ValidText(key, maxNodeKeyRunes) {
		return errx.ErrInvalidParam
	}
	builtinNode, err := s.nodeRepo.FindByUserAndKey(ctx, 0, key)
	if err != nil && !errors.Is(err, dberr.ErrNotFound) {
		return err
	}
	if builtinNode != nil {
		return errx.ErrInvalidParam
	}
	return s.nodeRepo.DeleteByUserAndKey(ctx, userID, key)
}

// ListPresets 合并返回系统内置与当前用户覆写/自定义的写作管道方案。
func (s *Service) ListPresets(ctx context.Context, userID int64) ([]model.PipelinePreset, error) {
	if userID <= 0 {
		return nil, errx.ErrInvalidParam
	}
	rows, err := s.presetRepo.ListByUserIDs(ctx, 0, userID)
	if err != nil {
		return nil, err
	}
	return MergePresets(rows), nil
}

// CreatePreset 创建新的用户自定义管道方案。
func (s *Service) CreatePreset(ctx context.Context, userID int64, in PresetInput) (*model.PipelinePreset, error) {
	name := strings.TrimSpace(in.Name)
	if userID <= 0 || !strx.ValidText(name, maxPresetNameRunes) {
		return nil, errx.ErrInvalidParam
	}
	desc, mode, nodeKeysJSON, err := NormalizePresetInput(in.Description, in.Mode, in.NodeKeys)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	preset := &model.PipelinePreset{
		UserID:      userID,
		PresetKey:   "",
		Name:        name,
		Description: desc,
		Mode:        mode,
		NodeKeys:    nodeKeysJSON,
		Builtin:     false,
		IsDefault:   false,
		SortOrder:   defaultCustomPresetSortOrder,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.presetRepo.Create(ctx, preset); err != nil {
		return nil, err
	}
	return preset, nil
}

// UpdatePreset 更新用户自定义方案，或为当前用户写入系统内置方案的个人覆写行（单条写语句天然原子，无需外层事务）。
func (s *Service) UpdatePreset(ctx context.Context, userID, id int64, in PresetInput) (*model.PipelinePreset, error) {
	name := strings.TrimSpace(in.Name)
	if userID <= 0 || id <= 0 || !strx.ValidText(name, maxPresetNameRunes) {
		return nil, errx.ErrInvalidParam
	}
	desc, mode, nodeKeysJSON, err := NormalizePresetInput(in.Description, in.Mode, in.NodeKeys)
	if err != nil {
		return nil, err
	}

	target, err := s.presetRepo.FindVisibleByID(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	target.Name = name
	target.Description = desc
	target.Mode = mode
	target.NodeKeys = nodeKeysJSON
	target.UpdatedAt = now

	// 业务规则：编辑系统内置方案（user_id=0）时，复用 target 写入当前用户覆写行（ID 归零防撞主键，RETURNING 回填真实 id/is_default）
	if target.UserID == 0 {
		target.ID = 0
		target.UserID = userID
		target.Builtin = true
		target.CreatedAt = now
		if err := s.presetRepo.UpsertBuiltinOverride(ctx, target, []string{
			"name", "description", "mode", "node_keys", "builtin", "sort_order", "updated_at",
		}); err != nil {
			return nil, err
		}
		return target, nil
	}

	if err := s.presetRepo.UpdateFields(ctx, userID, target.ID, name, desc, mode, nodeKeysJSON); err != nil {
		return nil, err
	}
	return target, nil
}

// DeletePreset 校验目标非系统内置方案后，删除当前用户的自定义管道方案。
func (s *Service) DeletePreset(ctx context.Context, userID, id int64) error {
	if userID <= 0 || id <= 0 {
		return errx.ErrInvalidParam
	}
	target, err := s.presetRepo.FindVisibleByID(ctx, userID, id)
	if err != nil {
		return err
	}
	if target.Builtin || target.UserID == 0 {
		return errx.ErrInvalidParam
	}
	return s.presetRepo.DeleteByID(ctx, userID, id)
}

// SetDefaultPreset 先在事务外查询目标方案，再在最短事务内原子清除旧默认标记并设置新默认。
func (s *Service) SetDefaultPreset(ctx context.Context, userID, id int64) (*model.PipelinePreset, error) {
	if userID <= 0 || id <= 0 {
		return nil, errx.ErrInvalidParam
	}

	target, err := s.presetRepo.FindVisibleByID(ctx, userID, id)
	if err != nil {
		return nil, err
	}

	err = s.presetRepo.Transaction(ctx, func(txRepo *repo.PipelinePresetRepo) error {
		if err := txRepo.ClearDefaultByUser(ctx, userID); err != nil {
			return err
		}

		now := time.Now()
		target.IsDefault = true
		target.UpdatedAt = now
		if target.UserID == 0 {
			target.ID = 0
			target.UserID = userID
			target.Builtin = true
			target.CreatedAt = now
			return txRepo.UpsertBuiltinOverride(ctx, target, []string{"is_default", "updated_at"})
		}
		return txRepo.SetDefaultByID(ctx, userID, target.ID)
	})
	if err != nil {
		return nil, err
	}
	return target, nil
}

// NormalizePresetInput 统一规整创建/更新管道方案时的描述、编排模式与节点列表 JSON。
func NormalizePresetInput(desc, mode string, nodeKeys []string) (string, string, string, error) {
	desc = strings.TrimSpace(desc)
	if !strx.WithinRunes(desc, maxPresetDescRunes) {
		return "", "", "", errx.ErrInvalidParam
	}
	desc = cmp.Or(desc, defaultCustomPresetDesc)
	mode = strings.TrimSpace(mode)
	if mode != ModeSupervisor {
		mode = ModePipeline
	}
	cleaned := make([]string, 0, len(nodeKeys))
	for _, k := range nodeKeys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if !strx.ValidText(k, maxNodeKeyRunes) {
			return "", "", "", errx.ErrInvalidParam
		}
		cleaned = append(cleaned, k)
	}
	if len(cleaned) == 0 {
		return "", "", "", errx.ErrInvalidParam
	}
	if len(cleaned) > MaxNodesPerPreset {
		return "", "", "", errx.ErrTooManyRoles
	}
	b, err := json.Marshal(cleaned)
	if err != nil {
		return "", "", "", errx.ErrInvalidParam
	}
	return desc, mode, string(b), nil
}

// MergeNodes 合并系统内置节点（user_id=0）与用户覆写/自定义节点，并按 sort_order、id 升序输出。
func MergeNodes(rows []*model.PipelineNode) []model.PipelineNode {
	merged := make(map[string]model.PipelineNode, len(rows))
	for _, row := range rows {
		if row == nil {
			continue
		}
		item := *row
		if prev, exists := merged[item.Key]; exists {
			if prev.Builtin {
				item.Builtin = true
			}
			item.EnName = cmp.Or(item.EnName, prev.EnName)
			item.ShortDesc = cmp.Or(item.ShortDesc, prev.ShortDesc)
			if item.SortOrder == defaultCustomNodeSortOrder && prev.SortOrder > 0 && prev.SortOrder != defaultCustomNodeSortOrder {
				item.SortOrder = prev.SortOrder
			}
		}
		merged[item.Key] = item
	}

	out := make([]model.PipelineNode, 0, len(merged))
	for _, node := range merged {
		out = append(out, node)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SortOrder != out[j].SortOrder {
			return out[i].SortOrder < out[j].SortOrder
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// MergePresets 合并系统内置管道方案（user_id=0）与用户覆写/自定义方案，并按 sort_order、id 升序输出。
func MergePresets(rows []*model.PipelinePreset) []model.PipelinePreset {
	byPresetKey := make(map[string]model.PipelinePreset, len(rows))
	customs := make([]model.PipelinePreset, 0, len(rows))
	for _, row := range rows {
		if row == nil {
			continue
		}
		item := *row
		if item.PresetKey != "" {
			if prev, exists := byPresetKey[item.PresetKey]; exists {
				if prev.Builtin {
					item.Builtin = true
				}
				if item.SortOrder == defaultCustomPresetSortOrder && prev.SortOrder > 0 && prev.SortOrder != defaultCustomPresetSortOrder {
					item.SortOrder = prev.SortOrder
				}
			}
			byPresetKey[item.PresetKey] = item
		} else {
			customs = append(customs, item)
		}
	}

	out := make([]model.PipelinePreset, 0, len(byPresetKey)+len(customs))
	for _, p := range byPresetKey {
		out = append(out, p)
	}
	out = append(out, customs...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].SortOrder != out[j].SortOrder {
			return out[i].SortOrder < out[j].SortOrder
		}
		return out[i].ID < out[j].ID
	})
	return out
}
