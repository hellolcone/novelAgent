package memory

import (
	"testing"

	"novelagent/agent/internal/llm"
	"novelagent/agent/internal/model"
)

func TestCheckAlignment(t *testing.T) {
	baseCfg := llm.RuntimeConfig{
		BaseURL:            "https://api.example.com/v1",
		APIKey:             "sk-test",
		EmbeddingModel:     "text-embedding-3-small",
		EmbeddingDimension: 1536,
	}

	cases := []struct {
		name  string
		novel *model.Novel
		cfg   llm.RuntimeConfig
		want  AlignStatus
	}{
		{
			name:  "no embedding model configured skips",
			novel: &model.Novel{EmbeddingModel: "text-embedding-3-small", EmbeddingDim: 1536},
			cfg:   llm.RuntimeConfig{BaseURL: "https://api.example.com/v1", APIKey: "sk-test"},
			want:  AlignSkipped,
		},
		{
			name:  "unbound novel with configured embedding",
			novel: &model.Novel{EmbeddingModel: "", EmbeddingDim: 0},
			cfg:   baseCfg,
			want:  AlignUnbound,
		},
		{
			name:  "exact match",
			novel: &model.Novel{EmbeddingModel: "text-embedding-3-small", EmbeddingDim: 1536},
			cfg:   baseCfg,
			want:  AlignMatched,
		},
		{
			name:  "different model name mismatches",
			novel: &model.Novel{EmbeddingModel: "bge-m3", EmbeddingDim: 1536},
			cfg:   baseCfg,
			want:  AlignMismatch,
		},
		{
			name:  "same model different dimension mismatches",
			novel: &model.Novel{EmbeddingModel: "text-embedding-3-small", EmbeddingDim: 512},
			cfg:   baseCfg,
			want:  AlignMismatch,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CheckAlignment(tc.novel, tc.cfg); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
