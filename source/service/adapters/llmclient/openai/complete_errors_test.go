package openai

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/retry"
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

// A custom endpoint on a blocked address never answers: verify must not read
// that as an authenticated key (it used to come back ErrLLMPermanent → active).
func TestComplete_BlockedEndpointIsUnreachable(t *testing.T) {
	srv, _ := newTestServer(t, func(w http.ResponseWriter, _ *http.Request) {
		t.Error("the SSRF guard let a loopback request through")
	})
	cfg := DefaultConfig()
	cfg.APIKey = "k"
	cfg.BaseURL = srv.URL
	cfg.MaxRetries = 0
	c, err := NewWithHTTPClient(cfg, retry.NewSSRFGuardedHTTPClient())
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Complete(context.Background(), []output.LLMMessage{{Role: output.LLMRoleUser, Content: "hi"}}, output.LLMCompleteOptions{Model: "m", MaxTokens: 1})
	if !errors.Is(err, output.ErrLLMUnreachable) || errors.Is(err, output.ErrLLMUnauthorized) {
		t.Fatalf("err = %v, want ErrLLMUnreachable", err)
	}
}
