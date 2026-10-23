package gemini

import (
	"bytes"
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
	var gotPath string
	_, c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_ = readAll(r)
		gotPath = r.URL.Path
		if key := r.Header.Get("x-goog-api-key"); key != "test" {
			t.Errorf("x-goog-api-key header = %q", key)
		}
		fmt.Fprint(w, `{"candidates":[{"content":{"role":"model","parts":[{"text":"hello"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":5,"totalTokenCount":15}}`)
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
	// Vertex Express path: /v1/publishers/google/models/{model}:generateContent
	wantPath := "/v1/publishers/google/models/gemini-2.5-flash:generateContent"
	if gotPath != wantPath {
		t.Errorf("path = %q, want %q", gotPath, wantPath)
	}
}

func TestComplete_RetryOn500(t *testing.T) {
	var calls int
	_, c := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls < 2 {
			http.Error(w, `{"error":{"code":500,"message":"boom","status":"INTERNAL"}}`, http.StatusInternalServerError)
			return
		}
		fmt.Fprint(w, `{"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]},"finishReason":"STOP"}],"usageMetadata":{}}`)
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
		http.Error(w, `{"error":{"code":401,"message":"bad key","status":"UNAUTHENTICATED"}}`, http.StatusUnauthorized)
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
		DefaultModel: "gemini-2.5-flash",
	}, &http.Client{Transport: rt})
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	return c
}

func TestSendMessage_ToolUseRoundTrip(t *testing.T) {
	// args is an object; finishReason STOP but has functionCall → FinishToolUse.
	const body = `{
		"candidates":[{"content":{"role":"model","parts":[
			{"text":"thinking"},
			{"functionCall":{"name":"read_file","args":{"path":"/workspace/README.md"}}}
		]},"finishReason":"STOP"}],
		"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":20,"totalTokenCount":120}}`
	c := newSendClient(t, func(r *http.Request) (*http.Response, error) {
		want := "/v1/publishers/google/models/gemini-2.5-flash:generateContent"
		if r.URL.Path != want {
			t.Errorf("path = %q, want %q", r.URL.Path, want)
			return jsonResp(400, `{}`), nil
		}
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
	if resp.ToolCalls[0].Name != "read_file" {
		t.Errorf("tool name = %q", resp.ToolCalls[0].Name)
	}
	// ID encodes name for round-trip.
	if !strings.HasPrefix(resp.ToolCalls[0].ID, "read_file:") {
		t.Errorf("tool ID = %q, want prefix read_file:", resp.ToolCalls[0].ID)
	}
}

func TestSendMessage_ConsecutiveIterationsPreserveRequestPrefix(t *testing.T) {
	var requests []map[string]json.RawMessage
	client := newSendClient(t, func(r *http.Request) (*http.Response, error) {
		var req map[string]json.RawMessage
		if err := json.Unmarshal(readAll(r), &req); err != nil {
			t.Fatal(err)
		}
		requests = append(requests, req)
		return jsonResp(200, `{"candidates":[{"content":{"role":"model","parts":[{"functionCall":{"name":"read_file","args":{"path":"a.go"}},"thoughtSignature":"sig"}]},"finishReason":"STOP"}]}`), nil
	})
	messages := []output.LLMMessage{
		{Role: output.LLMRoleSystem, Content: "stable session instruction"},
		{Role: output.LLMRoleUser, Content: "earlier question"},
		{Role: output.LLMRoleAssistant, ToolCalls: []output.LLMToolCall{{
			ID: "read_file:0", Name: "read_file", Arguments: json.RawMessage(`{"path":"earlier.go"}`), ThoughtSignature: "earlier-sig",
		}}},
		{Role: ToolResultRole("read_file:0"), Content: "earlier file contents"},
		{Role: output.LLMRoleAssistant, Content: "earlier answer"},
		{Role: output.LLMRoleUser, Content: "read the file"},
	}
	tools := []output.ToolSchema{
		{Name: "write_file", Description: "Write a file", Schema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`)},
		{Name: "read_file", Description: "Read a file", Schema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`)},
	}
	opts := output.LLMSendOptions{Model: "gemini-3.8-flash"}
	resp, err := client.SendMessage(context.Background(), messages, tools, opts)
	if err != nil || len(resp.ToolCalls) != 1 {
		t.Fatalf("first response=%+v err=%v", resp, err)
	}
	messages = append(messages,
		output.LLMMessage{Role: output.LLMRoleAssistant, Content: resp.Content, ToolCalls: resp.ToolCalls},
		output.LLMMessage{Role: ToolResultRole(resp.ToolCalls[0].ID), Content: "file contents"},
	)
	// A caller's tool order must not affect the wire representation, nor may
	// conversion sort the caller's slice in place.
	if tools[0].Name != "write_file" {
		t.Fatal("SendMessage mutated the caller's tools")
	}
	tools[0], tools[1] = tools[1], tools[0]
	if _, err := client.SendMessage(context.Background(), messages, tools, opts); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 2 {
		t.Fatalf("requests=%d, want 2", len(requests))
	}
	for _, field := range []string{"system_instruction", "tools", "generationConfig"} {
		if len(requests[0][field]) == 0 || !bytes.Equal(requests[0][field], requests[1][field]) {
			t.Fatalf("%s changed between iterations", field)
		}
	}
	var before, after []json.RawMessage
	if err := json.Unmarshal(requests[0]["contents"], &before); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(requests[1]["contents"], &after); err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before)+2 {
		t.Fatalf("contents lengths=%d/%d", len(before), len(after))
	}
	for i := range before {
		if !bytes.Equal(before[i], after[i]) {
			t.Fatalf("earlier content %d changed between iterations", i)
		}
	}
}

func TestSendMessage_PermanentError(t *testing.T) {
	c := newSendClient(t, func(r *http.Request) (*http.Response, error) {
		return jsonResp(401, `{"error":{"code":401,"message":"bad key","status":"UNAUTHENTICATED"}}`), nil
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
	if got := c.ModelLimits("gemini-2.5-flash"); got.ContextWindow != 0 {
		t.Errorf("adapter must not ship model config = %+v", got)
	}
}

func TestDefaultConfig_VertexExpress(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.BaseURL != "https://aiplatform.googleapis.com" {
		t.Errorf("BaseURL = %q", cfg.BaseURL)
	}
	if cfg.DefaultModel != "gemini-2.5-flash" {
		t.Errorf("DefaultModel = %q", cfg.DefaultModel)
	}
	profile, err := ResolveProfile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if profile.Mode != ModeExpress {
		t.Errorf("mode = %q", profile.Mode)
	}
	want := "/v1/publishers/google/models/gemini-2.5-flash:generateContent"
	if p := profile.GenerateContentPath("gemini-2.5-flash"); p != want {
		t.Errorf("GenerateContentPath = %q", p)
	}
}

func TestRegional_URLAuthAndThinkingBody(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		if r.Header.Get("x-goog-api-key") != "" {
			t.Errorf("regional must not send x-goog-api-key")
		}
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		fmt.Fprint(w, `{"candidates":[{"content":{"role":"model","parts":[{"text":"ok"}]},"finishReason":"STOP"}],"usageMetadata":{}}`)
	}))
	t.Cleanup(srv.Close)

	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Project = "proj-1"
	cfg.Location = "us-east1"
	cfg.AccessToken = "tok-regional"
	cfg.DefaultModel = "gemini-3.8-flash"
	cfg.MaxRetries = 0
	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Complete(context.Background(), nil, output.LLMCompleteOptions{}); err != nil {
		t.Fatal(err)
	}
	wantPath := "/v1/projects/proj-1/locations/us-east1/publishers/google/models/gemini-3.8-flash:generateContent"
	if gotPath != wantPath {
		t.Errorf("path = %q, want %q", gotPath, wantPath)
	}
	if gotAuth != "Bearer tok-regional" {
		t.Errorf("Authorization = %q", gotAuth)
	}
	genCfg, _ := gotBody["generationConfig"].(map[string]any)
	think, _ := genCfg["thinkingConfig"].(map[string]any)
	if think["thinkingLevel"] != "MEDIUM" {
		t.Errorf("thinkingLevel = %v, want MEDIUM via caps (got body %#v)", think["thinkingLevel"], gotBody)
	}
}

func TestNew_RegionalRequiresProjectAndLocation(t *testing.T) {
	_, err := New(Config{Project: "only-project", AccessToken: "t"})
	if err == nil {
		t.Fatal("expected error when LOCATION missing")
	}
}
