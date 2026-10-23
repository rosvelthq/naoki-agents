package deepseek

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"naokiagents/service/core/ports/output"
)

type vertexTransport func(*http.Request) (*http.Response, error)

func (f vertexTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestVertexRequests(t *testing.T) {
	for _, level := range []string{"", "LOW", "MEDIUM", "HIGH"} {
		for _, path := range []string{"complete", "send", "stream"} {
			t.Run(path+"/"+level, func(t *testing.T) {
				cfg := DefaultConfig()
				cfg.Project, cfg.Location, cfg.DefaultModel = "test-project", "global", "deepseek-v4.1-flash-maas"
				tokens, calls := 0, 0
				cfg.TokenSource = func() (string, error) { tokens++; return "fake-oauth", nil }
				cfg.ReasoningDefault = func(model string) string {
					if model != cfg.DefaultModel {
						t.Errorf("catalog model = %q", model)
					}
					return level
				}
				transport := vertexTransport(func(r *http.Request) (*http.Response, error) {
					calls++
					if r.URL.String() != "https://aiplatform.googleapis.com/v1/projects/test-project/locations/global/endpoints/openapi/chat/completions" {
						t.Errorf("URL = %s", r.URL)
					}
					if r.Header.Get("Authorization") != "Bearer fake-oauth" {
						t.Errorf("auth = %q", r.Header.Get("Authorization"))
					}
					var body struct {
						Model    string         `json:"model"`
						Thinking *thinkingOpt   `json:"thinking"`
						Kwargs   map[string]any `json:"chat_template_kwargs"`
						Messages []struct {
							Content []contentPart `json:"content"`
						} `json:"messages"`
					}
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Fatal(err)
					}
					if body.Model != "deepseek-ai/"+cfg.DefaultModel {
						t.Errorf("wire model = %q", body.Model)
					}
					if body.Thinking != nil {
						t.Errorf("Vertex ignores the native thinking field; got %+v", body.Thinking)
					}
					if on, _ := body.Kwargs["thinking"].(bool); on != (level != "") {
						t.Errorf("chat_template_kwargs = %+v for level %q", body.Kwargs, level)
					}
					parts := body.Messages[0].Content
					if len(parts) != 3 || parts[0].Text != "describe" || parts[1].ImageURL.URL != "https://images.invalid/photo.png" || parts[2].ImageURL.URL != "data:image/png;base64,YWJj" {
						t.Fatalf("content = %+v", parts)
					}
					response := `{"choices":[{"message":{"role":"assistant","content":"ok","reasoning_content":"reason"},"finish_reason":"stop"}],"usage":{"prompt_tokens":4808,"completion_tokens":2,"total_tokens":4810,"prompt_tokens_details":{"cached_tokens":4608}}}`
					if path == "stream" {
						response = "data: " + strings.Replace(response, `"message":`, `"delta":`, 1) + "\n\ndata: [DONE]\n\n"
					}
					return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(response))}, nil
				})
				client, err := NewWithHTTPClient(cfg, &http.Client{Transport: transport})
				if err != nil {
					t.Fatal(err)
				}
				messages := []output.LLMMessage{{Role: output.LLMRoleUser, ContentParts: []output.LLMContentPart{
					{Type: "text", Text: "describe"}, {Type: "image", ImageURL: "https://images.invalid/photo.png"}, {Type: "image", ImageB64: "YWJj", MediaType: "image/png"},
				}}}
				var usage output.LLMTokenUsage
				if path == "complete" {
					result, err := client.Complete(context.Background(), messages, output.LLMCompleteOptions{})
					if err != nil {
						t.Fatal(err)
					}
					usage = result.Usage
				} else {
					opts := output.LLMSendOptions{}
					if path == "stream" {
						opts.OnContentDelta = func(string) {}
					}
					result, err := client.SendMessage(context.Background(), messages, nil, opts)
					if err != nil {
						t.Fatal(err)
					}
					usage = result.Usage
					if result.ReasoningContent != "reason" {
						t.Errorf("reasoning = %q", result.ReasoningContent)
					}
				}
				if calls != 1 || tokens != 1 {
					t.Fatalf("calls=%d tokens=%d", calls, tokens)
				}
				if usage.PromptTokens != 200 || usage.CacheReadTokens != 4608 || usage.CompletionTokens != 2 || usage.TotalTokens != 4810 || usage.Model != cfg.DefaultModel {
					t.Fatalf("usage = %+v", usage)
				}
			})
		}
	}
}

func TestUsageCacheFormats(t *testing.T) {
	for _, tc := range []struct {
		name, fields string
		hit, miss    int
	}{
		{"omitted", "", 0, 4808}, {"null", `,"prompt_tokens_details":null`, 0, 4808},
		{"zero", `,"prompt_tokens_details":{"cached_tokens":0}`, 0, 4808},
		{"vertex", `,"prompt_tokens_details":{"cached_tokens":4608}`, 4608, 200},
		{"native", `,"prompt_cache_hit_tokens":4000,"prompt_cache_miss_tokens":808`, 4000, 808},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var usage chatUsage
			if err := json.Unmarshal([]byte(fmt.Sprintf(`{"prompt_tokens":4808,"completion_tokens":2,"total_tokens":4810%s}`, tc.fields)), &usage); err != nil {
				t.Fatal(err)
			}
			got := tokenUsage("model", usage)
			if got.CacheReadTokens != tc.hit || got.PromptTokens != tc.miss || got.CompletionTokens != 2 {
				t.Fatalf("usage = %+v", got)
			}
		})
	}
}

func TestVertexAuthFailureDoesNotSend(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Project = "project"
	cfg.Location = "global"
	want := errors.New("token failed")
	cfg.TokenSource = func() (string, error) { return "", want }
	client, err := NewWithHTTPClient(cfg, &http.Client{Transport: vertexTransport(func(*http.Request) (*http.Response, error) { t.Fatal("request sent without token"); return nil, nil })})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = client.Complete(context.Background(), nil, output.LLMCompleteOptions{}); err == nil {
		t.Fatal("expected token error")
	}
	cfg.Location = "us-east1"
	if _, err = New(cfg); err == nil {
		t.Fatal("expected non-global rejection")
	}
}

func TestNativeDeepSeekKeepsAPIKeyURLAndThinking(t *testing.T) {
	cfg := DefaultConfig()
	cfg.APIKey = "native-key"
	cfg.Project = "project"
	cfg.Location = "global"
	cfg.ReasoningDefault = func(string) string { return "HIGH" }
	client, err := NewWithHTTPClient(cfg, &http.Client{Transport: vertexTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://api.deepseek.com/chat/completions" || r.Header.Get("Authorization") != "Bearer native-key" {
			t.Fatalf("native request = %s", r.URL)
		}
		var req chatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.Model != "deepseek-v4-flash" || req.Thinking == nil || req.Thinking.Type != "disabled" {
			t.Fatalf("request = %+v", req)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"ok"}}]}`))}, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.SendMessage(context.Background(), nil, nil, output.LLMSendOptions{}); err != nil {
		t.Fatal(err)
	}
}
