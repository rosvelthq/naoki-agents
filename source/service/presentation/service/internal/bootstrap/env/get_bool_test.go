package env_test

import (
	"testing"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

func TestGetBool_UnsetDefaultFalse(t *testing.T) {
	t.Setenv("NAOKI_TEST_BOOL", "")

	if env.GetBool("NAOKI_TEST_BOOL").Default(false) {
		t.Fatal("expected false default")
	}
}

func TestGetBool_TruthyValues(t *testing.T) {
	for _, v := range []string{"1", "true", "TRUE", " yes ", "on"} {
		t.Run(v, func(t *testing.T) {
			t.Setenv("NAOKI_TEST_BOOL", v)
			if !env.GetBool("NAOKI_TEST_BOOL").Default(false) {
				t.Fatalf("expected true for %q", v)
			}
		})
	}
}

func TestGetBool_OtherValuesFalse(t *testing.T) {
	t.Setenv("NAOKI_TEST_BOOL", "no")
	if env.GetBool("NAOKI_TEST_BOOL").Default(true) {
		t.Fatal("expected false for unrecognized value")
	}
}
