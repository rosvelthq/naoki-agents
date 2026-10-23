package llmregistry

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/ports/output"
)

type fixedLimitsClient struct {
	output.LLMClient
	contextWindow int
}

func (c fixedLimitsClient) ModelLimits(string) output.ModelLimits {
	return output.ModelLimits{ContextWindow: c.contextWindow}
}

type fixedLimitsCatalog struct {
	contextWindow int
	err           error
}

func (c fixedLimitsCatalog) QuoteLLMUsage(appvars.PriceInput) (appvars.PriceQuote, error) {
	return appvars.PriceQuote{}, c.err
}

func (c fixedLimitsCatalog) ModelLimits(string, time.Time) (int, error) {
	return c.contextWindow, c.err
}

func (fixedLimitsCatalog) SupportsVision(string, time.Time) bool { return false }

func (fixedLimitsCatalog) ModelCapabilities(string, time.Time) appvars.ModelCapabilities {
	return appvars.ModelCapabilities{}
}

func TestRegistry_Client_UnknownProviderUsesMock(t *testing.T) {
	r := NewFromEnv()
	c1 := r.Client("not-a-real-provider")
	c2 := r.Client("not-a-real-provider")
	if c1 == nil || c1 != c2 {
		t.Fatal("expected stable mock client for unknown provider")
	}
}

func TestStrictRoutingClient_PreflightModel_UnknownProvider(t *testing.T) {
	r := NewFromEnv()
	err := r.StrictRoutingClient().PreflightModel(context.Background(), "unknown/model")
	if !errors.Is(err, output.ErrLLMUnknownProvider) {
		t.Fatalf("err = %v, want ErrLLMUnknownProvider", err)
	}
}

func TestStrictRoutingClient_ConnectionRefResolvesRegionalClient(t *testing.T) {
	t.Setenv("EXTERNALS__LLMS_ENUM", "VERTEX_US_EAST1")
	t.Setenv("EXTERNALS__LLMS__VERTEX_US_EAST1__ADAPTER", "gemini_native")
	t.Setenv("EXTERNALS__LLMS__VERTEX_US_EAST1__PROJECT", "proj-1")
	t.Setenv("EXTERNALS__LLMS__VERTEX_US_EAST1__LOCATION", "us-east1")
	t.Setenv("EXTERNALS__LLMS__VERTEX_US_EAST1__DEFAULT_MODEL", "gemini-3.8-flash")
	t.Setenv("EXTERNALS__LLMS__VERTEX_US_EAST1__ACCESS_TOKEN", "tok-test")
	t.Setenv("EXTERNALS__LLMS__VERTEX_US_EAST1__BASE_URL", "https://example.invalid")

	r := NewFromEnv(fixedLimitsCatalog{})
	client, ok := r.ClientIfConfigured("vertex-us-east1")
	if !ok || client == nil {
		t.Fatal("expected regional connection client from LLMS_ENUM")
	}
	if err := r.StrictRoutingClient().PreflightModel(context.Background(), "vertex-us-east1/gemini-3.8-flash"); err != nil {
		t.Fatalf("connection ref should resolve: %v", err)
	}
	if got := APIModelID("vertex-us-east1/gemini-3.8-flash"); got != "gemini-3.8-flash" {
		t.Fatalf("APIModelID = %q", got)
	}
}

func TestStrictRoutingClient_PreflightModel_UnprefixedJobModel(t *testing.T) {
	r := NewFromEnv(fixedLimitsCatalog{})
	r.mu.Lock()
	r.byName = map[string]output.LLMClient{"openai": r.mock}
	r.mu.Unlock()
	if err := r.StrictRoutingClient().PreflightModel(context.Background(), "gpt-4o"); err != nil {
		t.Fatalf("unprefixed job model should route: %v", err)
	}
}

func TestStrictRoutingClient_PreflightModel_ProviderNotConfigured(t *testing.T) {
	r := NewFromEnv()
	err := r.StrictRoutingClient().PreflightModel(context.Background(), "openai/gpt-4o")
	if !errors.Is(err, output.ErrLLMProviderNotConfigured) {
		t.Fatalf("err = %v, want ErrLLMProviderNotConfigured", err)
	}
}

func TestCatalogLimitsClient_UsesTheLiveCatalogPolicy(t *testing.T) {
	client := catalogLimitsClient{
		LLMClient: fixedLimitsClient{contextWindow: 950_000},
		pricing:   fixedLimitsCatalog{contextWindow: 850_000},
	}
	if got := client.ModelLimits("deepseek-v4-flash"); got.ContextWindow != 850_000 {
		t.Fatalf("context window=%d, want live catalog value", got.ContextWindow)
	}
}

func TestCatalogLimitsClient_LeavesEmptyWhenModelIsAbsentFromCatalog(t *testing.T) {
	client := catalogLimitsClient{
		LLMClient: fixedLimitsClient{contextWindow: 95_000},
		pricing:   fixedLimitsCatalog{err: appvars.ErrCatalogMiss},
	}
	if got := client.ModelLimits("legacy-model"); got.ContextWindow != 95_000 {
		t.Fatalf("context window=%d, want inner client value when catalog misses", got.ContextWindow)
	}
}

func TestCatalogLimitsClient_DoesNotHideAmbiguousCatalog(t *testing.T) {
	client := catalogLimitsClient{
		LLMClient: fixedLimitsClient{contextWindow: 95_000},
		pricing:   fixedLimitsCatalog{err: appvars.ErrCatalogAmbiguous},
	}
	if got := client.ModelLimits("ambiguous-model"); got.ContextWindow != 0 {
		t.Fatalf("context window=%d, want rejected catalog", got.ContextWindow)
	}
}

func TestCatalogLimitsClient_DoesNotReactivateRetiredModel(t *testing.T) {
	client := catalogLimitsClient{
		LLMClient: fixedLimitsClient{contextWindow: 95_000},
		pricing:   fixedLimitsCatalog{err: appvars.ErrCatalogInactive},
	}
	if got := client.ModelLimits("retired-model"); got.ContextWindow != 0 {
		t.Fatalf("context window=%d, want retired catalog model rejected", got.ContextWindow)
	}
}
