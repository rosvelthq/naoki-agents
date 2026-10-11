package llmregistry

import (
	"testing"
	"time"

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

func TestCatalog_ReasoningDefault(t *testing.T) {
	t.Parallel()
	c := catalog{pricing: capsCatalog{limits: 1000, caps: appvars.ModelCapabilities{
		Reasoning: &appvars.ReasoningCaps{Levels: []string{"LOW", "MEDIUM"}, Default: "MEDIUM"},
	}}}
	if got, ok := c.ReasoningDefault("gemini-3.8-flash"); !ok || got != "MEDIUM" {
		t.Fatalf("got (%q, %v)", got, ok)
	}
}

func TestCatalog_EmptyRowOmitsReasoning(t *testing.T) {
	t.Parallel()
	c := catalog{pricing: capsCatalog{limits: 1000}}
	if got, ok := c.ReasoningDefault("gemini-2.5-flash"); !ok || got != "" {
		t.Fatalf("got (%q, %v)", got, ok)
	}
}

func TestCatalog_MissOmitsReasoning(t *testing.T) {
	t.Parallel()
	c := catalog{pricing: capsCatalog{limitsErr: appvars.ErrCatalogMiss}}
	if got, ok := c.ReasoningDefault("gemini-3.8-flash"); ok || got != "" {
		t.Fatalf("got (%q, %v)", got, ok)
	}
}

// The host maps the catalog's answers onto the router's three cases: a priced
// row is available, a miss is unknown (the adapter's own limits stand), and
// an ambiguous or retired row is rejected.
func TestCatalog_ModelLimitsMapsCatalogErrors(t *testing.T) {
	if got := (catalog{pricing: capsCatalog{limits: 850_000}}).ModelLimits("m"); !got.Available || got.Rejected || got.ContextWindow != 850_000 {
		t.Fatalf("priced row: %+v", got)
	}
	if got := (catalog{pricing: capsCatalog{limitsErr: appvars.ErrCatalogMiss}}).ModelLimits("m"); got.Available || got.Rejected {
		t.Fatalf("miss: %+v, want neither available nor rejected", got)
	}
	for _, err := range []error{appvars.ErrCatalogAmbiguous, appvars.ErrCatalogInactive} {
		if got := (catalog{pricing: capsCatalog{limitsErr: err}}).ModelLimits("m"); !got.Rejected || got.Available {
			t.Fatalf("%v: %+v, want rejected", err, got)
		}
	}
}
