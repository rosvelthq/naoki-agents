package router

import (
	"context"
	"testing"

	platformllm "naokiagents/platform/llm"
	servicellm "naokiagents/services/llm"
	gemini "naokiagents/services/llm/providers/gemini"
)

// fixedClient reports a context window of its own, as an adapter would.
type fixedClient struct{ contextWindow int }

func (fixedClient) Complete(context.Context, []platformllm.Message, platformllm.CompleteOptions) (platformllm.CompleteResult, error) {
	return platformllm.CompleteResult{}, nil
}
func (fixedClient) SendMessage(context.Context, []platformllm.Message, []platformllm.ToolSchema, platformllm.SendOptions) (platformllm.SendResponse, error) {
	return platformllm.SendResponse{}, nil
}
func (c fixedClient) ModelLimits(string) platformllm.ModelLimits {
	return platformllm.ModelLimits{ContextWindow: c.contextWindow}
}

type fixedCatalog struct {
	limits    servicellm.CatalogModelLimits
	reasoning string
}

func (c fixedCatalog) ModelLimits(string) servicellm.CatalogModelLimits { return c.limits }
func (c fixedCatalog) ReasoningDefault(string) (string, bool) {
	return c.reasoning, c.limits.Available
}

// The catalog decides the usable window; a model it does not know keeps the
// adapter's own; a model it rejects (retired, ambiguous) gets none at all, so
// nothing sizes a prompt for a model the catalog will not stand behind.
func TestCatalogLimitsClient(t *testing.T) {
	cases := map[string]struct {
		catalog servicellm.CatalogModelLimits
		want    int
	}{
		"catalog value wins":       {servicellm.CatalogModelLimits{ContextWindow: 850_000, Available: true}, 850_000},
		"absent keeps the adapter": {servicellm.CatalogModelLimits{}, 95_000},
		"rejected gets nothing":    {servicellm.CatalogModelLimits{Rejected: true}, 0},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			c := catalogLimitsClient{Client: fixedClient{contextWindow: 95_000}, catalog: fixedCatalog{limits: tc.catalog}}
			if got := c.ModelLimits("m").ContextWindow; got != tc.want {
				t.Fatalf("context window = %d, want %d", got, tc.want)
			}
		})
	}
	if got := (catalogLimitsClient{Client: fixedClient{contextWindow: 7}}).ModelLimits("m").ContextWindow; got != 7 {
		t.Fatalf("no catalog: context window = %d, want the adapter's 7", got)
	}
}

// Gemini's thinking level comes from the catalog row when there is one: its
// default if set, none if the row is empty; a model without a row falls back
// to the built-in defaults.
func TestGeminiCapsFromCatalog(t *testing.T) {
	present := servicellm.CatalogModelLimits{ContextWindow: 1, Available: true}
	if got := geminiCapsFromCatalog(fixedCatalog{limits: present, reasoning: "high"}).Resolve("gemini-x"); got.ThinkingLevel != "high" {
		t.Fatalf("row with default: %+v, want high", got)
	}
	if got := geminiCapsFromCatalog(fixedCatalog{limits: present}).Resolve("gemini-x"); got.ThinkingLevel != "" {
		t.Fatalf("empty row: %+v, want no thinking level", got)
	}
	model := "gemini-3.8-flash"
	want := gemini.DefaultCapabilities.Resolve(model)
	if got := geminiCapsFromCatalog(fixedCatalog{}).Resolve(model); got != want {
		t.Fatalf("no row: %+v, want defaults %+v", got, want)
	}
	if got := geminiCapsFromCatalog(nil).Resolve(model); got != want {
		t.Fatalf("no catalog: %+v, want defaults %+v", got, want)
	}
}
