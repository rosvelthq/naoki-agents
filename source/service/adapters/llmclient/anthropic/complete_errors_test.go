package anthropic

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"naokiagents/service/core/ports/output"
)

// BYOK verify calls Complete and trusts only ErrLLMUnauthorized to mark a key
// bad; a raw 401 made an invalid key look valid.
func TestComplete_TypedErrors(t *testing.T) {
	for _, tc := range []struct {
		status int
		want   error
	}{
		{http.StatusUnauthorized, output.ErrLLMUnauthorized},
		{http.StatusForbidden, output.ErrLLMUnauthorized},
		{http.StatusBadRequest, output.ErrLLMPermanent},
		{http.StatusServiceUnavailable, output.ErrLLMTransient},
	} {
		_, c := newTestServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(`{"error":{"message":"nope","type":"x"}}`))
		})
		_, err := c.Complete(context.Background(), []output.LLMMessage{{Role: output.LLMRoleUser, Content: "hi"}}, output.LLMCompleteOptions{Model: "m", MaxTokens: 1})
		if !errors.Is(err, tc.want) {
			t.Errorf("status %d: err = %v, want %v", tc.status, err, tc.want)
		}
	}
}
