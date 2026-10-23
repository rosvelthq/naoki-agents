package anthropic

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"naokiagents/service/core/ports/output"
)

type deadlineTransport struct{ body bool }

func (d deadlineTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if d.body {
		return &http.Response{StatusCode: http.StatusOK, Body: deadlineBody{ctx: req.Context()}}, nil
	}
	<-req.Context().Done()
	return nil, req.Context().Err()
}

type deadlineBody struct{ ctx context.Context }

func (b deadlineBody) Read([]byte) (int, error) {
	<-b.ctx.Done()
	return 0, b.ctx.Err()
}
func (deadlineBody) Close() error { return nil }

func TestModelCallsBoundHTTP(t *testing.T) {
	for _, tc := range []struct {
		name     string
		body     bool
		complete bool
		stream   bool
	}{
		{name: "headers"},
		{name: "body", body: true},
		{name: "stream body", body: true, stream: true},
		{name: "complete body", body: true, complete: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			cfg.APIKey = "test-key"
			cfg.Timeout = 20 * time.Millisecond
			cfg.MaxRetries = 0
			client, err := NewWithHTTPClient(cfg, &http.Client{Transport: deadlineTransport{body: tc.body}})
			if err != nil {
				t.Fatal(err)
			}
			// Production parents may have no deadline. A safety deadline keeps
			// this test finite if the adapter loses its own timeout.
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			started := time.Now()
			if tc.complete {
				_, err = client.Complete(ctx, nil, output.LLMCompleteOptions{})
			} else {
				opts := output.LLMSendOptions{}
				if tc.stream {
					opts.OnContentDelta = func(string) {}
				}
				_, err = client.SendMessage(ctx, nil, nil, opts)
			}
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("error = %v", err)
			}
			if time.Since(started) >= 500*time.Millisecond {
				t.Fatal("call used parent deadline instead of configured timeout")
			}
		})
	}
}

func TestCallTimeoutDefaultsAndPreservesEarlierDeadline(t *testing.T) {
	for _, timeout := range []time.Duration{0, -time.Second} {
		ctx, cancel := withCallTimeout(context.Background(), timeout)
		deadline, ok := ctx.Deadline()
		cancel()
		if !ok || time.Until(deadline) > DefaultConfig().Timeout {
			t.Fatal("missing default deadline")
		}
	}
	parent, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	ctx, stop := withCallTimeout(parent, time.Hour)
	defer stop()
	got, _ := ctx.Deadline()
	want, _ := parent.Deadline()
	if !got.Equal(want) {
		t.Fatal("extended parent deadline")
	}
}
