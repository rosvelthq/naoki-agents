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
	if got := c.ModelLimits("deepseek-v4-pro"); got.ContextWindow != 0 {
		t.Errorf("adapter must not ship model config = %+v", got)
	}
}

// A streamed turn asks for its usage (stream_options.include_usage) and reads
// it from the last chunk, cache split included. Without the option the server
// never sends it and the turn is billed as zero tokens.
func TestSendMessage_StreamReportsUsage(t *testing.T) {
	_, c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Stream        bool `json:"stream"`
			StreamOptions *struct {
				IncludeUsage bool `json:"include_usage"`
			} `json:"stream_options"`
		}
		_ = json.Unmarshal(readAll(r), &body)
		if !body.Stream || body.StreamOptions == nil || !body.StreamOptions.IncludeUsage {
			t.Errorf("streamed request must ask for usage: %+v", body)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"id\":\"x\",\"model\":\"m\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hola\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"id\":\"x\",\"model\":\"m\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, `data: {"id":"x","model":"m","choices":[],"usage":{"prompt_tokens":120,"completion_tokens":7,"total_tokens":127,"prompt_cache_hit_tokens":100,"prompt_cache_miss_tokens":20}}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	})
	var deltas strings.Builder
	resp, err := c.SendMessage(context.Background(), []output.LLMMessage{{Role: output.LLMRoleUser, Content: "hi"}}, nil,
		output.LLMSendOptions{Model: "m", OnContentDelta: func(d string) { deltas.WriteString(d) }})
	if err != nil {
		t.Fatal(err)
	}
	if deltas.String() != "hola" || resp.Content != "hola" {
		t.Fatalf("content %q / deltas %q", resp.Content, deltas.String())
	}
	u := resp.Usage
	if u.PromptTokens != 20 || u.CacheReadTokens != 100 || u.CompletionTokens != 7 || u.TotalTokens != 127 {
		t.Fatalf("usage = %+v, want prompt 20 (non-cached), cache read 100, completion 7, total 127", u)
	}
}
