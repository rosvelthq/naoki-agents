package llmcredential

import (
	"errors"
	"testing"
)

func TestValidateOpenAICompatibleConfig_NormalizesEndpointAndPreservesModels(t *testing.T) {
	baseURL, models, err := ValidateOpenAICompatibleConfig(" https://models.example/v1/ ", []string{"Model-A", "org/Model-B"})
	if err != nil {
		t.Fatal(err)
	}
	if baseURL != "https://models.example/v1" {
		t.Fatalf("baseURL = %q", baseURL)
	}
	if len(models) != 2 || models[1] != "org/Model-B" {
		t.Fatalf("models = %#v", models)
	}
}

func TestValidateOpenAICompatibleConfig_RejectsUnsafeOrInvalidInput(t *testing.T) {
	for _, tc := range []struct {
		name, baseURL string
		models        []string
	}{
		{"http", "http://example.com/v1", []string{"m"}},
		{"userinfo", "https://key@example.com/v1", []string{"m"}},
		{"query", "https://example.com/v1?x=1", []string{"m"}},
		{"empty models", "https://example.com/v1", nil},
		{"duplicate models", "https://example.com/v1", []string{"m", "m"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := ValidateOpenAICompatibleConfig(tc.baseURL, tc.models)
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("err = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestNew_OnlyCustomProviderAcceptsEndpointConfig(t *testing.T) {
	if _, err := New(ProviderOpenAI, "team", []byte("sealed"), "last", "https://example.com/v1", nil, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want ErrInvalid", err)
	}
	credential, err := New(ProviderOpenAICompatible, "team", []byte("sealed"), "last", "https://example.com/v1/", []string{"org/Model"}, "")
	if err != nil || credential.BaseURL != "https://example.com/v1" || credential.Models[0] != "org/Model" {
		t.Fatalf("credential = %+v, err = %v", credential, err)
	}
}
