package llmregistry

import (
	"testing"
	"time"

	geminillm "naokiagents/service/adapters/llmclient/gemini"
	"naokiagents/service/core/domain/appvars"
)

type capsCatalog struct {
	limits    int
	limitsErr error
	caps      appvars.ModelCapabilities
}

func (c capsCatalog) QuoteLLMUsage(appvars.PriceInput) (appvars.PriceQuote, error) {
	return appvars.PriceQuote{}, appvars.ErrCatalogMiss
}
func (c capsCatalog) ModelLimits(string, time.Time) (int, error) { return c.limits, c.limitsErr }
func (capsCatalog) SupportsVision(string, time.Time) bool        { return false }
func (c capsCatalog) ModelCapabilities(string, time.Time) appvars.ModelCapabilities {
	return c.caps
}

func TestGeminiCapsFromCatalog_PrefersReasoningDefault(t *testing.T) {
	t.Parallel()
	r := geminiCapsFromCatalog(capsCatalog{
		limits: 1000,
		caps: appvars.ModelCapabilities{
			Reasoning: &appvars.ReasoningCaps{Levels: []string{"LOW", "MEDIUM"}, Default: "MEDIUM"},
		},
	})
	if got := r.Resolve("gemini-3.8-flash").ThinkingLevel; got != "MEDIUM" {
		t.Fatalf("got %q", got)
	}
}

func TestGeminiCapsFromCatalog_EmptyRowOmitsThinking(t *testing.T) {
	t.Parallel()
	r := geminiCapsFromCatalog(capsCatalog{limits: 1000})
	if got := r.Resolve("gemini-2.5-flash").ThinkingLevel; got != "" {
		t.Fatalf("got %q, want empty", got)
	}
}

func TestGeminiCapsFromCatalog_MissFallsBackToDefault(t *testing.T) {
	t.Parallel()
	r := geminiCapsFromCatalog(capsCatalog{limitsErr: appvars.ErrCatalogMiss})
	if got := r.Resolve("gemini-3.8-flash").ThinkingLevel; got != "MEDIUM" {
		t.Fatalf("got %q, want MEDIUM fallback", got)
	}
	_ = geminillm.DefaultCapabilities
}
