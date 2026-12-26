package pipeline

import (
	"context"
	"errors"
	"strings"
	"testing"

	"novelagent/agent/internal/model"
	"novelagent/common/errx"
)

func TestMergeNodes(t *testing.T) {
	rows := []*model.PipelineNode{
		{ID: 1, UserID: 0, Key: "world", Name: "选题·世界观", EnName: "World", ShortDesc: "内置简介", Builtin: true, SortOrder: 10},
		{ID: 2, UserID: 0, Key: "planner", Name: "大纲策划师", EnName: "Planner", ShortDesc: "策划简介", Builtin: true, SortOrder: 20},
		// 用户覆写 planner，省略 en_name / short_desc / sort_order 时应继承内置默认值并保留 builtin=true
		{ID: 10, UserID: 3, Key: "planner", Name: "我的策划", EnName: "", ShortDesc: "", SystemPrompt: "custom", Builtin: false, SortOrder: 100},
		// 用户自定义节点
		{ID: 11, UserID: 3, Key: "fight", Name: "动作分镜", EnName: "fight", ShortDesc: "打斗", Builtin: false, SortOrder: 100},
	}

	got := MergeNodes(rows)
	if len(got) != 3 {
		t.Fatalf("expected 3 merged nodes, got %d", len(got))
	}
	if got[0].Key != "world" || got[1].Key != "planner" || got[2].Key != "fight" {
		t.Fatalf("unexpected order: %+v", got)
	}
	p := got[1]
	if !p.Builtin || p.Name != "我的策划" || p.EnName != "Planner" || p.ShortDesc != "策划简介" || p.SortOrder != 20 {
		t.Fatalf("builtin override merge failed: %+v", p)
	}
}

func TestMergePresets(t *testing.T) {
	rows := []*model.PipelinePreset{
		{ID: 1, UserID: 0, PresetKey: "preset-fast", Name: "极速日更流", Builtin: true, IsDefault: false, SortOrder: 10},
		{ID: 2, UserID: 0, PresetKey: "preset-full", Name: "精修高潮流", Builtin: true, IsDefault: false, SortOrder: 20},
		// 用户覆写 preset-fast 并设为默认
		{ID: 8, UserID: 3, PresetKey: "preset-fast", Name: "我的日更流", Builtin: true, IsDefault: true, SortOrder: 100},
		// 用户自定义方案
		{ID: 9, UserID: 3, PresetKey: "", Name: "悬疑流", Builtin: false, IsDefault: false, SortOrder: 100},
	}

	got := MergePresets(rows)
	if len(got) != 3 {
		t.Fatalf("expected 3 merged presets, got %d", len(got))
	}
	if got[0].PresetKey != "preset-fast" || got[0].Name != "我的日更流" || !got[0].IsDefault || !got[0].Builtin || got[0].SortOrder != 10 {
		t.Fatalf("preset builtin override merge failed: %+v", got[0])
	}
	if got[1].PresetKey != "preset-full" || got[2].Name != "悬疑流" {
		t.Fatalf("unexpected preset order: %+v", got)
	}
}

func TestNormalizePresetInput(t *testing.T) {
	desc, mode, jsonStr, err := NormalizePresetInput("   ", " supervisor ", []string{" planner ", "writer"})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if desc != defaultCustomPresetDesc || mode != ModeSupervisor || jsonStr != `["planner","writer"]` {
		t.Fatalf("unexpected normalized output: desc=%q mode=%q json=%s", desc, mode, jsonStr)
	}
	if _, mode2, _, err := NormalizePresetInput("", "unknown", []string{"planner"}); err != nil || mode2 != ModePipeline {
		t.Fatalf("expected fallback to pipeline mode, got mode=%q err=%v", mode2, err)
	}
	if _, _, _, err := NormalizePresetInput(strings.Repeat("描", maxPresetDescRunes+1), ModePipeline, []string{"planner"}); !errors.Is(err, errx.ErrInvalidParam) {
		t.Fatalf("expected ErrInvalidParam for overly long description, got %v", err)
	}
	if _, _, _, err := NormalizePresetInput("d", ModePipeline, []string{"1", "2", "3", "4", "5", "6"}); err == nil {
		t.Fatalf("expected error when exceeding max nodes per preset")
	}
}

func TestUpsertNodeValidation(t *testing.T) {
	svc := New(nil, nil)
	ctx := context.Background()

	cases := []struct {
		name string
		in   UpsertNodeInput
	}{
		{
			name: "whitespace key",
			in:   UpsertNodeInput{Key: "   ", Name: "节点", SystemPrompt: "prompt"},
		},
		{
			name: "whitespace name",
			in:   UpsertNodeInput{Key: "custom", Name: "  \t ", SystemPrompt: "prompt"},
		},
		{
			name: "whitespace system prompt",
			in:   UpsertNodeInput{Key: "custom", Name: "节点", SystemPrompt: "   "},
		},
		{
			name: "key exceeds limit",
			in:   UpsertNodeInput{Key: strings.Repeat("k", maxNodeKeyRunes+1), Name: "节点", SystemPrompt: "prompt"},
		},
		{
			name: "name exceeds limit",
			in:   UpsertNodeInput{Key: "custom", Name: strings.Repeat("名", maxNodeNameRunes+1), SystemPrompt: "prompt"},
		},
		{
			name: "en_name exceeds limit",
			in:   UpsertNodeInput{Key: "custom", Name: "节点", EnName: strings.Repeat("e", maxNodeEnNameRunes+1), SystemPrompt: "prompt"},
		},
		{
			name: "short_desc exceeds limit",
			in:   UpsertNodeInput{Key: "custom", Name: "节点", ShortDesc: strings.Repeat("简", maxNodeShortDescRunes+1), SystemPrompt: "prompt"},
		},
		{
			name: "system_prompt exceeds limit",
			in:   UpsertNodeInput{Key: "custom", Name: "节点", SystemPrompt: strings.Repeat("词", maxNodeSystemPromptRunes+1)},
		},
		{
			name: "model exceeds limit",
			in:   UpsertNodeInput{Key: "custom", Name: "节点", SystemPrompt: "prompt", Model: strings.Repeat("m", maxNodeModelRunes+1)},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.UpsertNode(ctx, 1, tc.in); !errors.Is(err, errx.ErrInvalidParam) {
				t.Fatalf("expected ErrInvalidParam, got %v", err)
			}
		})
	}
}

func TestPresetValidation(t *testing.T) {
	svc := New(nil, nil)
	ctx := context.Background()

	invalidInputs := []PresetInput{
		{Name: "   ", NodeKeys: []string{"writer"}},
		{Name: strings.Repeat("方", maxPresetNameRunes+1), NodeKeys: []string{"writer"}},
		{Name: "合法方案", Description: strings.Repeat("说", maxPresetDescRunes+1), NodeKeys: []string{"writer"}},
	}

	for _, in := range invalidInputs {
		if _, err := svc.CreatePreset(ctx, 1, in); !errors.Is(err, errx.ErrInvalidParam) {
			t.Fatalf("CreatePreset(%+v) expected ErrInvalidParam, got %v", in, err)
		}
		if _, err := svc.UpdatePreset(ctx, 1, 10, in); !errors.Is(err, errx.ErrInvalidParam) {
			t.Fatalf("UpdatePreset(%+v) expected ErrInvalidParam, got %v", in, err)
		}
	}

	if err := svc.DeleteNode(ctx, 1, "   "); !errors.Is(err, errx.ErrInvalidParam) {
		t.Fatalf("DeleteNode whitespace key expected ErrInvalidParam, got %v", err)
	}
	if err := svc.DeleteNode(ctx, 1, strings.Repeat("k", maxNodeKeyRunes+1)); !errors.Is(err, errx.ErrInvalidParam) {
		t.Fatalf("DeleteNode overly long key expected ErrInvalidParam, got %v", err)
	}
}
