package llmregistry

import (
	"errors"
	"fmt"
	"testing"

	"naokiagents/service/core/ports/output"
	servicellm "naokiagents/services/llm"
)

func TestConnectionsFromEnv_PreservesConnectionAndLegacyFields(t *testing.T) {
	t.Setenv("EXTERNALS__LLMS_ENUM", "VERTEX_US_EAST1")
	t.Setenv("EXTERNALS__LLMS__VERTEX_US_EAST1__ADAPTER", "gemini_native")
	t.Setenv("EXTERNALS__LLMS__VERTEX_US_EAST1__API_KEY", "new-key")
	t.Setenv("EXTERNALS__LLMS__VERTEX_US_EAST1__BASE_URL", "https://vertex.example")
	t.Setenv("EXTERNALS__LLMS__VERTEX_US_EAST1__DEFAULT_MODEL", "gemini-new")
	t.Setenv("EXTERNALS__LLMS__VERTEX_US_EAST1__PROJECT", "project")
	t.Setenv("EXTERNALS__LLMS__VERTEX_US_EAST1__LOCATION", "us-east1")
	t.Setenv("EXTERNALS__LLMS__VERTEX_US_EAST1__ACCESS_TOKEN", "access-token")
	t.Setenv("EXTERNALS__DEEPSEEK__API_KEY", "legacy-key")

	connections := connectionsFromEnv()
	var vertex servicellm.Connection
	var legacyFound bool
	for _, connection := range connections {
		switch connection.ID {
		case "VERTEX_US_EAST1":
			vertex = connection
		case "deepseek":
			legacyFound = connection.Legacy && connection.APIKey == "legacy-key"
		}
	}
	if vertex.Adapter != "gemini_native" || vertex.APIKey != "new-key" || vertex.BaseURL != "https://vertex.example" || vertex.DefaultModel != "gemini-new" || vertex.Project != "project" || vertex.Location != "us-east1" || vertex.AccessToken != "access-token" {
		t.Fatalf("unexpected vertex connection: %#v", vertex)
	}
	if !legacyFound {
		t.Fatal("legacy deepseek connection was not preserved")
	}
}

func TestRouting_EquivalentForNewAndLegacyConnections(t *testing.T) {
	t.Setenv("EXTERNALS__LLMS_ENUM", "OPENAI,VERTEX_US_EAST1")
	t.Setenv("EXTERNALS__LLMS__OPENAI__ADAPTER", "mock")
	t.Setenv("EXTERNALS__LLMS__VERTEX_US_EAST1__ADAPTER", "gemini_native")
	t.Setenv("EXTERNALS__LLMS__VERTEX_US_EAST1__PROJECT", "project")
	t.Setenv("EXTERNALS__LLMS__VERTEX_US_EAST1__LOCATION", "us-east1")
	t.Setenv("EXTERNALS__LLMS__VERTEX_US_EAST1__ACCESS_TOKEN", "token")
	t.Setenv("EXTERNALS__DEEPSEEK__API_KEY", "legacy-key")

	r := NewFromEnv()
	for _, tc := range []struct {
		model     string
		provider  string
		clientTyp string
	}{
		{"gpt-4o", "openai", "router.catalogLimitsClient"},
		{"openai/gpt-4o", "openai", "router.catalogLimitsClient"},
		{"deepseek-v4-flash", "deepseek", "router.catalogLimitsClient"},
		{"", "deepseek", "router.catalogLimitsClient"},
		{"vertex-us-east1/gemini-3.8-flash", "VERTEX_US_EAST1", "router.catalogLimitsClient"},
	} {
		if provider, err := RouteProviderForModel(tc.model); err != nil || provider != tc.provider {
			t.Fatalf("RouteProviderForModel(%q) = (%q, %v), want %q", tc.model, provider, err, tc.provider)
		}
		if err := r.StrictRoutingClient().PreflightModel(tc.model); err != nil {
			t.Fatalf("PreflightModel(%q): %v", tc.model, err)
		}
		if got := fmt.Sprintf("%T", r.ClientForModel(tc.model)); got != tc.clientTyp {
			t.Fatalf("ClientForModel(%q) = %s, want %s", tc.model, got, tc.clientTyp)
		}
	}
	if got := fmt.Sprintf("%T", r.Client("VERTEX_US_EAST1")); got != "router.catalogLimitsClient" {
		t.Fatalf("regional client = %s", got)
	}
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
	err := r.StrictRoutingClient().PreflightModel("unknown/model")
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
	r := NewFromEnv()
	if client, ok := r.ClientIfConfigured("vertex-us-east1"); !ok || client == nil {
		t.Fatal("expected regional connection client from LLMS_ENUM")
	}
	if err := r.StrictRoutingClient().PreflightModel("vertex-us-east1/gemini-3.8-flash"); err != nil {
		t.Fatalf("connection ref should resolve: %v", err)
	}
}

func TestStrictRoutingClient_PreflightModel_UnprefixedJobModel(t *testing.T) {
	t.Setenv("EXTERNALS__LLMS_ENUM", "OPENAI")
	t.Setenv("EXTERNALS__LLMS__OPENAI__ADAPTER", "mock")
	r := NewFromEnv()
	if err := r.StrictRoutingClient().PreflightModel("gpt-4o"); err != nil {
		t.Fatalf("unprefixed job model should route: %v", err)
	}
}

func TestStrictRoutingClient_PreflightModel_ProviderNotConfigured(t *testing.T) {
	r := NewFromEnv()
	err := r.StrictRoutingClient().PreflightModel("openai/gpt-4o")
	if !errors.Is(err, output.ErrLLMProviderNotConfigured) {
		t.Fatalf("err = %v, want ErrLLMProviderNotConfigured", err)
	}
}
