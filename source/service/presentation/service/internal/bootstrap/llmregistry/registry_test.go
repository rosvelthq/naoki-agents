package llmregistry

import (
	"errors"
	"testing"

	"naokiagents/service/core/ports/output"
)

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

func TestStrictRoutingClient_PreflightModel_ProviderNotConfigured(t *testing.T) {
	r := NewFromEnv()
	err := r.StrictRoutingClient().PreflightModel("openai/gpt-4o")
	if !errors.Is(err, output.ErrLLMProviderNotConfigured) {
		t.Fatalf("err = %v, want ErrLLMProviderNotConfigured", err)
	}
}
