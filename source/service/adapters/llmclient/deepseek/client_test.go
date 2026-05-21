package deepseek

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/ports/output"
)

func readAll(r *http.Request) []byte {
	b, _ := io.ReadAll(r.Body)
	r.Body.Close()
	return b
}

// newTestServer returns a server whose handler is h, plus a Client
// pointed at it with tight retry timings so tests don't sleep for 30s.
func newTestServer(t *testing.T, h http.HandlerFunc) (*httptest.Server, *Client) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	cfg := DefaultConfig()
	cfg.APIKey = "test"
	cfg.BaseURL = srv.URL
	cfg.MaxRetries = 2
	cfg.RetryBaseDelay = time.Millisecond
	cfg.RetryMaxDelay = 2 * time.Millisecond
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return srv, c
}

func TestComplete_HappyPath(t *testing.T) {
	var gotBody []byte
	_, c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotBody = readAll(r)
		if auth := r.Header.Get("Authorization"); auth != "Bearer test" {
			t.Errorf("auth header = %q", auth)
		}
		fmt.Fprint(w, `{"id":"i","model":"deepseek-chat","choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`)
	})
	res, err := c.Complete(context.Background(),
		[]output.LLMMessage{
			{Role: output.LLMRoleSystem, Content: "be helpful"},
			{Role: output.LLMRoleUser, Content: "hi"},
		},
		output.LLMCompleteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Content != "hello" {
		t.Errorf("content = %q", res.Content)
	}
	if res.Usage.TotalTokens != 15 {
		t.Errorf("usage wrong: %+v", res.Usage)
	}
	if res.Usage.CostUSD == 0 {
		t.Errorf("cost should be populated for deepseek-chat")
	}
	if !strings.Contains(string(gotBody), `"role":"system"`) {
		t.Errorf("system role missing from request body: %s", gotBody)
	}
}

func TestComplete_RetryOn500(t *testing.T) {
	var calls int
	_, c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls < 2 {
			http.Error(w, `{"error":{"message":"boom","type":"server"}}`, http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"ok"}}],"usage":{}}`)
	})
	_, err := c.Complete(context.Background(), nil, output.LLMCompleteOptions{})
	if err != nil {
		t.Fatalf("expected retry to succeed: %v", err)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2 (one retry)", calls)
	}
}

func TestComplete_NoRetryOn401(t *testing.T) {
	var calls int
	_, c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Error(w, `{"error":{"message":"bad key","type":"auth"}}`, http.StatusUnauthorized)
	})
	_, err := c.Complete(context.Background(), nil, output.LLMCompleteOptions{})
	if err == nil {
		t.Fatal("expected error")
	}
	if calls != 1 {
		t.Errorf("401 must not be retried; calls = %d", calls)
	}
	if !strings.Contains(err.Error(), "bad key") {
		t.Errorf("err missing API message: %v", err)
	}
}

func TestNew_RequiresAPIKey(t *testing.T) {
	if _, err := New(Config{}); err == nil {
		t.Error("expected error without API key")
	}
}

func TestPricing_Populated(t *testing.T) {
	if got := computeCost("deepseek-chat", 1_000_000, 1_000_000); got <= 0 {
		t.Errorf("expected non-zero cost for chat, got %v", got)
	}
	if got := computeCost("unknown-model", 1_000_000, 1_000_000); got != 0 {
		t.Errorf("unknown model should cost 0, got %v", got)
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{},
	}
}

func newSendClient(t *testing.T, rt roundTripperFunc) *Client {
	t.Helper()
	c, err := NewWithHTTPClient(Config{
		APIKey:       "test-key",
		BaseURL:      "https://example.invalid",
		DefaultModel: "deepseek-v4-pro",
	}, &http.Client{Transport: rt})
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	return c
}

func TestSendMessage_ToolUseRoundTrip(t *testing.T) {
	const body = `{
		"id":"x","model":"deepseek-v4-pro",
		"choices":[{"index":0,"message":{"role":"assistant","content":"thinking",
			"tool_calls":[{"id":"call_1","type":"function",
				"function":{"name":"read_file","arguments":"{\"path\":\"/workspace/README.md\"}"}}]},
			"finish_reason":"tool_calls"}],
		"usage":{"prompt_tokens":100,"completion_tokens":20,"total_tokens":120}}`
	c := newSendClient(t, func(r *http.Request) (*http.Response, error) {
		return jsonResp(200, body), nil
	})
	resp, err := c.SendMessage(context.Background(),
		[]output.LLMMessage{{Role: output.LLMRoleUser, Content: "go"}},
		[]output.ToolSchema{{Name: "read_file", Schema: json.RawMessage(`{"type":"object"}`)}},
		output.LLMSendOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.FinishReason != output.FinishToolUse || len(resp.ToolCalls) != 1 {
		t.Errorf("resp = %+v", resp)
	}
	if resp.Usage.CostUSD == 0 {
		t.Error("CostUSD = 0, want non-zero")
	}
}

func TestSendMessage_PermanentError(t *testing.T) {
	c := newSendClient(t, func(r *http.Request) (*http.Response, error) {
		return jsonResp(401, `{"error":{"message":"bad key","type":"auth"}}`), nil
	})
	_, err := c.SendMessage(context.Background(),
		[]output.LLMMessage{{Role: output.LLMRoleUser, Content: "go"}},
		nil, output.LLMSendOptions{})
	if err == nil || !errors.Is(err, output.ErrLLMPermanent) {
		t.Fatalf("err = %v, want ErrLLMPermanent", err)
	}
}

func TestModelLimits(t *testing.T) {
	c := newSendClient(t, func(r *http.Request) (*http.Response, error) { return nil, nil })
	if got := c.ModelLimits("deepseek-v4-pro"); got.ContextWindow == 0 {
		t.Errorf("known model = %+v", got)
	}
}
