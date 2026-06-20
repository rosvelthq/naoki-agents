package anthropic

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
		if key := r.Header.Get("x-api-key"); key != "test" {
			t.Errorf("x-api-key header = %q", key)
		}
		if v := r.Header.Get("anthropic-version"); v == "" {
			t.Error("anthropic-version header missing")
		}
		fmt.Fprint(w, `{"id":"msg_1","model":"claude-sonnet-4-6","content":[{"type":"text","text":"hello"}],"stop_reason":"end_turn","usage":{"input_tokens":10,"output_tokens":5}}`)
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
		t.Errorf("cost should be populated for claude-sonnet-4-6")
	}
	// System message must be extracted to top-level, not in messages array.
	if strings.Contains(string(gotBody), `"role":"system"`) {
		t.Errorf("system role must not appear inside messages: %s", gotBody)
	}
	if !strings.Contains(string(gotBody), `"system":"be helpful"`) {
		t.Errorf("system prompt missing from top-level field: %s", gotBody)
	}
}

func TestComplete_RetryOn500(t *testing.T) {
	var calls int
	_, c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls < 2 {
			http.Error(w, `{"type":"error","error":{"type":"api_error","message":"boom"}}`, http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, `{"content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`)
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
		http.Error(w, `{"type":"error","error":{"type":"authentication_error","message":"bad key"}}`, http.StatusUnauthorized)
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
	if got := computeCost("claude-sonnet-4-6", 1_000_000, 1_000_000); got <= 0 {
		t.Errorf("expected non-zero cost for claude-sonnet-4-6, got %v", got)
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
		DefaultModel: "claude-sonnet-4-6",
	}, &http.Client{Transport: rt})
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	return c
}

func TestSendMessage_ToolUseRoundTrip(t *testing.T) {
	// input is an object (not a string) — key difference from OpenAI/deepseek.
	const body = `{
		"id":"msg_2","model":"claude-sonnet-4-6",
		"content":[
			{"type":"text","text":"thinking"},
			{"type":"tool_use","id":"toolu_1","name":"read_file","input":{"path":"/workspace/README.md"}}
		],
		"stop_reason":"tool_use",
		"usage":{"input_tokens":100,"output_tokens":20}}`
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
	if resp.ToolCalls[0].Name != "read_file" || resp.ToolCalls[0].ID != "toolu_1" {
		t.Errorf("tool call = %+v", resp.ToolCalls[0])
	}
	if resp.Usage.CostUSD == 0 {
		t.Error("CostUSD = 0, want non-zero")
	}
	// Verify input tokens mapped to PromptTokens.
	if resp.Usage.PromptTokens != 100 {
		t.Errorf("PromptTokens = %d, want 100", resp.Usage.PromptTokens)
	}
}

func TestSendMessage_PermanentError(t *testing.T) {
	c := newSendClient(t, func(r *http.Request) (*http.Response, error) {
		return jsonResp(401, `{"type":"error","error":{"type":"authentication_error","message":"bad key"}}`), nil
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
	if got := c.ModelLimits("claude-sonnet-4-6"); got.ContextWindow == 0 {
		t.Errorf("known model = %+v", got)
	}
}

func TestSendMessage_PromptCacheEnabled(t *testing.T) {
	var gotBody []byte
	_, c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotBody = readAll(r)
		fmt.Fprint(w, `{"content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn",`+
			`"usage":{"input_tokens":10,"output_tokens":5,"cache_read_input_tokens":900,"cache_creation_input_tokens":100}}`)
	})
	resp, err := c.SendMessage(context.Background(),
		[]output.LLMMessage{
			{Role: output.LLMRoleSystem, Content: "be helpful"},
			{Role: output.LLMRoleUser, Content: "hi"},
		}, nil, output.LLMSendOptions{ReusablePrefix: true})
	if err != nil {
		t.Fatal(err)
	}
	s := string(gotBody)
	if !strings.Contains(s, `"cache_control"`) || !strings.Contains(s, `"type":"ephemeral"`) {
		t.Errorf("expected ephemeral cache_control breakpoint: %s", s)
	}
	if strings.Contains(s, `"system":"be helpful"`) {
		t.Errorf("system should be structured (array) when caching: %s", s)
	}
	if resp.Usage.CacheReadTokens != 900 || resp.Usage.CacheCreationTokens != 100 {
		t.Errorf("cache usage not mapped: %+v", resp.Usage)
	}
}

func TestSendMessage_PromptCacheDisabledKeepsStringSystem(t *testing.T) {
	var gotBody []byte
	_, c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotBody = readAll(r)
		fmt.Fprint(w, `{"content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`)
	})
	if _, err := c.SendMessage(context.Background(),
		[]output.LLMMessage{
			{Role: output.LLMRoleSystem, Content: "be helpful"},
			{Role: output.LLMRoleUser, Content: "hi"},
		}, nil, output.LLMSendOptions{}); err != nil {
		t.Fatal(err)
	}
	s := string(gotBody)
	if !strings.Contains(s, `"system":"be helpful"`) {
		t.Errorf("system should be a plain string without caching: %s", s)
	}
	if strings.Contains(s, `"cache_control"`) {
		t.Errorf("no cache_control expected when caching disabled: %s", s)
	}
}
