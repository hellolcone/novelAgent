package validator

import (
	"strings"
	"testing"
)

type sampleReq struct {
	ID       int64    `validate:"required"`
	Key      string   `validate:"trim,required,max=16,nodekey"`
	Title    string   `validate:"trim,required,max=5"`
	Mode     string   `validate:"trim,oneof=pipeline|supervisor"`
	NodeKeys []string `validate:"trim,required,max=3,item_max=16,item_nodekey"`
	Content  string   `validate:"max=10"` // 不加 trim，保留中文首行缩进
	Password string   `validate:"required,min=6"`
}

func TestRequestValidator_TrimAndPreservesUntrimmedFields(t *testing.T) {
	v := New()
	req := &sampleReq{
		ID:       1,
		Key:      "  fight_dir  ",
		Title:    "  剑来  ",
		Mode:     " pipeline ",
		NodeKeys: []string{" planner ", " writer "},
		Content:  "　　夜色如墨",
		Password: "  secret  ",
	}

	if err := v.Validate(nil, req); err != nil {
		t.Fatalf("expected valid request, got err: %v", err)
	}
	if req.Key != "fight_dir" || req.Title != "剑来" || req.Mode != "pipeline" {
		t.Fatalf("expected trimmed fields, got %+v", req)
	}
	if req.NodeKeys[0] != "planner" || req.NodeKeys[1] != "writer" {
		t.Fatalf("expected trimmed slice elements, got %+v", req.NodeKeys)
	}
	if req.Content != "　　夜色如墨" {
		t.Fatalf("content leading full-width spaces must be preserved, got %q", req.Content)
	}
	if req.Password != "  secret  " {
		t.Fatalf("password spaces must be preserved, got %q", req.Password)
	}
}

func TestRequestValidator_RejectsInvalidCases(t *testing.T) {
	v := New()
	base := func() *sampleReq {
		return &sampleReq{
			ID:       1,
			Key:      "planner",
			Title:    "标题",
			Mode:     "pipeline",
			NodeKeys: []string{"planner"},
			Content:  "正文",
			Password: "password",
		}
	}

	cases := []struct {
		name   string
		mutate func(*sampleReq)
	}{
		{"blank_after_trim", func(r *sampleReq) { r.Title = "   \t  " }},
		{"exceed_chinese_runes", func(r *sampleReq) { r.Title = "六个中文字符" }},
		{"invalid_nodekey", func(r *sampleReq) { r.Key = "非法 key" }},
		{"invalid_oneof", func(r *sampleReq) { r.Mode = "unknown" }},
		{"too_many_nodekeys", func(r *sampleReq) { r.NodeKeys = []string{"a", "b", "c", "d"} }},
		{"blank_item_in_nodekeys", func(r *sampleReq) { r.NodeKeys = []string{"planner", "   "} }},
		{"non_positive_id", func(r *sampleReq) { r.ID = 0 }},
		{"content_too_long", func(r *sampleReq) { r.Content = strings.Repeat("字", 11) }},
		{"password_too_short", func(r *sampleReq) { r.Password = "12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := base()
			tc.mutate(req)
			if err := v.Validate(nil, req); err == nil {
				t.Fatalf("case %s expected validation error, got nil", tc.name)
			}
		})
	}
}
