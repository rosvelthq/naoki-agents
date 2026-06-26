package send

import (
	"errors"
	"fmt"
	"testing"

	"naokiagents/service/core/domain/chat"
	"naokiagents/service/core/ports/output"
)

func TestMapLLMRoutingErr(t *testing.T) {
	other := errors.New("other")
	cases := []struct {
		name string
		in   error
		want error
	}{
		{
			name: "unknown provider",
			in:   fmt.Errorf("routing: %w", output.ErrLLMUnknownProvider),
			want: chat.ErrInvalid,
		},
		{
			name: "provider not configured",
			in:   fmt.Errorf("openai: %w", output.ErrLLMProviderNotConfigured),
			want: chat.ErrProviderUnavailable,
		},
		{
			name: "passthrough",
			in:   other,
			want: other,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := mapLLMRoutingErr(tc.in)
			if tc.name == "passthrough" {
				if got != tc.want {
					t.Fatalf("mapLLMRoutingErr(%v) = %v, want same error", tc.in, got)
				}
				return
			}
			if !errors.Is(got, tc.want) {
				t.Fatalf("mapLLMRoutingErr(%v) = %v, want errors.Is(..., %v)", tc.in, got, tc.want)
			}
		})
	}
}
