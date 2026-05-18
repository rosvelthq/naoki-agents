package env_test

import (
	"testing"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

func TestGetInt_UnsetUsesDefault(t *testing.T) {
	t.Setenv("NAOKI_TEST_INT", "")

	got, err := env.GetInt("NAOKI_TEST_INT").PositiveDefault(64)
	if err != nil {
		t.Fatalf("PositiveDefault: %v", err)
	}
	if got != 64 {
		t.Fatalf("got %d, want 64", got)
	}
}

func TestGetInt_ValidOverride(t *testing.T) {
	t.Setenv("NAOKI_TEST_INT", "128")

	got, err := env.GetInt("NAOKI_TEST_INT").PositiveDefault(64)
	if err != nil {
		t.Fatalf("PositiveDefault: %v", err)
	}
	if got != 128 {
		t.Fatalf("got %d, want 128", got)
	}
}

func TestGetInt_InvalidRejects(t *testing.T) {
	t.Setenv("NAOKI_TEST_INT", "0")

	_, err := env.GetInt("NAOKI_TEST_INT").PositiveDefault(64)
	if err == nil {
		t.Fatal("expected error for non-positive value")
	}
}

func TestGetInt_MalformedRejects(t *testing.T) {
	t.Setenv("NAOKI_TEST_INT", "nope")

	_, err := env.GetInt("NAOKI_TEST_INT").PositiveDefault(64)
	if err == nil {
		t.Fatal("expected error for malformed value")
	}
}
