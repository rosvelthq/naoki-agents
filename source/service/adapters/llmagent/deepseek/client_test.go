package deepseek_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	deepseekagent "naokiagents/service/adapters/llmagent/deepseek"
	"naokiagents/service/core/ports/output"
)

// roundTripperFunc lets a test stub a *http.Client without spinning a
// real test server.
type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func newClient(t *testing.T, rt roundTripperFunc) *deepseekagent.Client {
	t.Helper()
	c, err := deepseekagent.NewWithHTTPClient(deepseekagent.Config{
		APIKey:       "test-key",
		BaseURL:      "https://example.invalid",
		DefaultModel: "deepseek-v4-pro",
	}, &http.Client{Transport: rt})
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	return c
}

func jsonResp(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{},
	}
}

// TestSendMessage_ToolUseRoundTrip exercises the happy path: the
// provider responds with a tool_use, the adapter translates it to the
// port shape (FinishToolUse + ToolCalls populated).
func TestSendMessage_ToolUseRoundTrip(t *testing.T) {
	const body = `{
		"id":"x",
		"model":"deepseek-v4-pro",
		"choices":[{
			"index":0,
			"message":{
				"role":"assistant",
				"content":"thinking",
				"tool_calls":[{
					"id":"call_1",
					"type":"function",
					"function":{"name":"read_file","arguments":"{\"path\":\"/workspace/README.md\"}"}
				}]
			},
			"finish_reason":"tool_calls"
		}],
		"usage":{"prompt_tokens":100,"completion_tokens":20,"total_tokens":120}
	}`
	c := newClient(t, func(r *http.Request) (*http.Response, error) {
		return jsonResp(200, body), nil
	})

	resp, err := c.SendMessage(context.Background(),
		[]output.LLMMessage{{Role: output.LLMRoleUser, Content: "go"}},
		[]output.ToolSchema{{Name: "read_file", Schema: json.RawMessage(`{"type":"object"}`)}},
		output.LLMAgentOptions{},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.FinishReason != output.FinishToolUse {
		t.Errorf("FinishReason = %q, want tool_use", resp.FinishReason)
	}
	if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "read_file" {
		t.Errorf("ToolCalls = %+v", resp.ToolCalls)
	}
	if resp.Usage.PromptTokens != 100 || resp.Usage.CompletionTokens != 20 {
		t.Errorf("Usage = %+v", resp.Usage)
	}
	if resp.Usage.CostUSD == 0 {
		t.Error("CostUSD = 0, want non-zero for known model")
	}
}

// TestSendMessage_StopAndLength covers two non-tool finish reasons.
func TestSendMessage_StopAndLength(t *testing.T) {
	cases := []struct {
		apiReason  string
		wantReason output.FinishReason
	}{
		{"stop", output.FinishStop},
		{"length", output.FinishLength},
	}
	for _, tc := range cases {
		body := `{"id":"x","model":"deepseek-v4-pro","choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"` + tc.apiReason + `"}],"usage":{}}`
		c := newClient(t, func(r *http.Request) (*http.Response, error) {
			return jsonResp(200, body), nil
		})
		resp, err := c.SendMessage(context.Background(),
			[]output.LLMMessage{{Role: output.LLMRoleUser, Content: "go"}},
			nil, output.LLMAgentOptions{})
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", tc.apiReason, err)
		}
		if resp.FinishReason != tc.wantReason {
			t.Errorf("%s: FinishReason = %q, want %q", tc.apiReason, resp.FinishReason, tc.wantReason)
		}
	}
}

// TestSendMessage_PermanentError maps a 401 to ErrLLMPermanent (no
// retry) — the loop reads errors.Is to decide give-up vs retry.
func TestSendMessage_PermanentError(t *testing.T) {
	c := newClient(t, func(r *http.Request) (*http.Response, error) {
		return jsonResp(401, `{"error":{"message":"bad key","type":"auth"}}`), nil
	})
	_, err := c.SendMessage(context.Background(),
		[]output.LLMMessage{{Role: output.LLMRoleUser, Content: "go"}},
		nil, output.LLMAgentOptions{})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, output.ErrLLMPermanent) {
		t.Errorf("err = %v, want ErrLLMPermanent", err)
	}
}

// TestSendMessage_TransientErrorClass verifies a 503 maps to
// ErrLLMTransient after exhausting retries.
func TestSendMessage_TransientErrorClass(t *testing.T) {
	c, err := deepseekagent.NewWithHTTPClient(deepseekagent.Config{
		APIKey:         "test-key",
		BaseURL:        "https://example.invalid",
		DefaultModel:   "deepseek-v4-pro",
		MaxRetries:     1,
		RetryBaseDelay: time.Millisecond,
		RetryMaxDelay:  time.Millisecond,
	}, &http.Client{Transport: roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		return jsonResp(503, `{"error":{"message":"upstream","type":"server"}}`), nil
	})})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	_, err = c.SendMessage(context.Background(),
		[]output.LLMMessage{{Role: output.LLMRoleUser, Content: "go"}},
		nil, output.LLMAgentOptions{})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, output.ErrLLMTransient) {
		t.Errorf("err = %v, want ErrLLMTransient", err)
	}
}

// TestModelLimits returns table values for known models, zero for others.
func TestModelLimits(t *testing.T) {
	c := newClient(t, func(r *http.Request) (*http.Response, error) { return nil, nil })
	if got := c.ModelLimits("deepseek-v4-pro"); got.ContextWindow == 0 || got.MaxOutput == 0 {
		t.Errorf("known model = %+v", got)
	}
	if got := c.ModelLimits("not-a-model"); got != (output.ModelLimits{}) {
		t.Errorf("unknown model = %+v, want zero", got)
	}
}

// TestToolResultRoleEncoding round-trips a tool result message through
// toAPIMessages by inspecting the request body the adapter sends.
func TestToolResultRoleEncoding(t *testing.T) {
	var seen string
	c := newClient(t, func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		seen = string(b)
		return jsonResp(200, `{"choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{}}`), nil
	})
	_, err := c.SendMessage(context.Background(), []output.LLMMessage{
		{Role: output.LLMRoleUser, Content: "go"},
		{Role: deepseekagent.ToolResultRole("call_1"), Content: "result"},
	}, nil, output.LLMAgentOptions{})
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if !strings.Contains(seen, `"role":"tool"`) || !strings.Contains(seen, `"tool_call_id":"call_1"`) {
		t.Errorf("request body missing tool result fields: %s", seen)
	}
}
