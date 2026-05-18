package env_test

import (
	"testing"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

func TestGetString_UnsetUsesDefault(t *testing.T) {
	t.Setenv("NAOKI_TEST_STR", "")

	got := env.GetString("NAOKI_TEST_STR").Default("fallback")
	if got != "fallback" {
		t.Fatalf("got %q", got)
	}
}

func TestGetString_SetUsesValue(t *testing.T) {
	t.Setenv("NAOKI_TEST_STR", "hello")

	got := env.GetString("NAOKI_TEST_STR").Default("fallback")
	if got != "hello" {
		t.Fatalf("got %q", got)
	}
}

func TestGetString_WhitespaceOnlyUnset(t *testing.T) {
	t.Setenv("NAOKI_TEST_STR", "   ")

	got := env.GetString("NAOKI_TEST_STR").Default("fallback")
	if got != "fallback" {
		t.Fatalf("got %q", got)
	}
}
