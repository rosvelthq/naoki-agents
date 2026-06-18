package env_test

import (
	"strings"
	"testing"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

func TestGetInt_UnsetUsesDefault(t *testing.T) {
	t.Setenv("NAOKI_TEST_INT", "")

	got, err := env.GetInt("NAOKI_TEST_INT").IntDefault(64)
	if err != nil {
		t.Fatalf("IntDefault: %v", err)
	}
	if got != 64 {
		t.Fatalf("got %d, want 64", got)
	}
}

func TestGetInt_ValidOverride(t *testing.T) {
	t.Setenv("NAOKI_TEST_INT", "128")

	got, err := env.GetInt("NAOKI_TEST_INT").IntDefault(64)
	if err != nil {
		t.Fatalf("IntDefault: %v", err)
	}
	if got != 128 {
		t.Fatalf("got %d, want 128", got)
	}
}

func TestGetInt_PositiveDefaultRejectsZero(t *testing.T) {
	t.Setenv("NAOKI_TEST_INT", "0")

	_, err := env.GetInt("NAOKI_TEST_INT").PositiveDefault(64)
	if err == nil {
		t.Fatal("expected error for non-positive value")
	}
	if !strings.Contains(err.Error(), "positive integer") {
		t.Fatalf("error = %v", err)
	}
}

func TestGetInt_NonNegativeDefaultAllowsZero(t *testing.T) {
	t.Setenv("NAOKI_TEST_INT", "0")

	got, err := env.GetInt("NAOKI_TEST_INT").NonNegativeDefault(64)
	if err != nil {
		t.Fatalf("NonNegativeDefault: %v", err)
	}
	if got != 0 {
		t.Fatalf("got %d, want 0", got)
	}
}

func TestGetInt_NonNegativeDefaultRejectsNegative(t *testing.T) {
	t.Setenv("NAOKI_TEST_INT", "-1")

	_, err := env.GetInt("NAOKI_TEST_INT").NonNegativeDefault(64)
	if err == nil {
		t.Fatal("expected error for negative value")
	}
	if !strings.Contains(err.Error(), "non-negative integer") {
		t.Fatalf("error = %v", err)
	}
}

func TestGetInt_MalformedRejects(t *testing.T) {
	t.Setenv("NAOKI_TEST_INT", "nope")

	_, err := env.GetInt("NAOKI_TEST_INT").PositiveDefault(64)
	if err == nil {
		t.Fatal("expected error for malformed value")
	}
	if !strings.Contains(err.Error(), "must be an integer") {
		t.Fatalf("error = %v", err)
	}
}
