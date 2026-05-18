package env_test

import (
	"strings"
	"testing"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

func TestGetInt64_UnsetUsesDefault(t *testing.T) {
	t.Setenv("NAOKI_TEST_I64", "")

	got, err := env.GetInt64("NAOKI_TEST_I64").Int64Default(42)
	if err != nil {
		t.Fatal(err)
	}
	if got != 42 {
		t.Fatalf("got %d", got)
	}
}

func TestGetInt64_ValidValue(t *testing.T) {
	t.Setenv("NAOKI_TEST_I64", "99")

	got, err := env.GetInt64("NAOKI_TEST_I64").Int64Default(0)
	if err != nil {
		t.Fatal(err)
	}
	if got != 99 {
		t.Fatalf("got %d", got)
	}
}

func TestGetInt64_InvalidRejects(t *testing.T) {
	t.Setenv("NAOKI_TEST_I64", "abc")

	_, err := env.GetInt64("NAOKI_TEST_I64").Int64Default(0)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "NAOKI_TEST_I64") {
		t.Fatalf("error = %v", err)
	}
}
