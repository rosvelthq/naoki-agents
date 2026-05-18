package env_test

import (
	"testing"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

func TestNormalizeTCPListenAddr(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"", ":8080"},
		{"8080", ":8080"},
		{":9090", ":9090"},
		{"127.0.0.1:3000", "127.0.0.1:3000"},
		{" 8081 ", ":8081"},
	}
	for _, tc := range tests {
		if got := env.NormalizeTCPListenAddr(tc.in); got != tc.want {
			t.Errorf("NormalizeTCPListenAddr(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
