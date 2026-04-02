package anthropic

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
)

func testConfig(baseURL string) Config {
	cfg := DefaultConfig()
	cfg.APIKey = "test-key"
	cfg.BaseURL = baseURL
	cfg.Timeout = 5 * time.Second
	cfg.MaxRetries = 2
	cfg.RetryBaseDelay = 1 * time.Millisecond
	cfg.RetryMaxDelay = 10 * time.Millisecond
	return cfg
}

func TestSendMessage_BasicCompletion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "test-key" {
			t.Errorf("unexpected api key header: %s", r.Header.Get("x-api-key"))
		}
		if r.Header.Get("anthropic-version") != anthropicVersion {
			t.Errorf("unexpected anthropic-version: %s", r.Header.Get("anthropic-version"))
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected content type: %s", r.Header.Get("Content-Type"))
		}

		var req messagesRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}

		if req.Model != "claude-sonnet-4-20250514" {
			t.Errorf("expected model claude-sonnet-4-20250514, got %s", req.Model)
		}
		if req.System != "You are helpful." {
			t.Errorf("expected system prompt, got %q", req.System)
		}
		if len(req.Messages) != 1 {
			t.Errorf("expected 1 message (user only, system extracted), got %d", len(req.Messages))
		}
		if req.Stream {
			t.Error("expected stream=false")
		}

		resp := messagesResponse{
			ID:   "msg_123",
			Type: "message",
			Role: "assistant",
			Content: []contentBlock{
				{Type: "text", Text: "Hello! How can I help?"},
			},
			Model:      "claude-sonnet-4-20250514",
			StopReason: "end_turn",
			Usage:      apiUsage{InputTokens: 10, OutputTokens: 8},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client := New(testConfig(srv.URL))
	result, err := client.SendMessage(context.Background(), []ports.LLMMessage{
		{Role: ports.RoleSystem, Content: "You are helpful."},
		{Role: ports.RoleUser, Content: "Hello"},
	}, nil, ports.LLMOptions{})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Content != "Hello! How can I help?" {
		t.Errorf("unexpected content: %s", result.Content)
	}
	if result.FinishReason != ports.FinishStop {
		t.Errorf("unexpected finish reason: %s", result.FinishReason)
	}
	if result.Usage.TotalTokens != 18 {
		t.Errorf("unexpected total tokens: %d", result.Usage.TotalTokens)
	}
	if result.Usage.CostUSD == 0 {
		t.Error("expected non-zero CostUSD")
	}
}

func TestSendMessage_WithToolCalls(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req messagesRequest
		json.NewDecoder(r.Body).Decode(&req)

		if len(req.Tools) != 1 {
			t.Errorf("expected 1 tool, got %d", len(req.Tools))
		}
		if req.Tools[0].Name != "read_file" {
			t.Errorf("unexpected tool name: %s", req.Tools[0].Name)
		}

		resp := messagesResponse{
			ID:   "msg_456",
			Type: "message",
			Role: "assistant",
			Content: []contentBlock{
				{
					Type:  "tool_use",
					ID:    "toolu_abc123",
					Name:  "read_file",
					Input: json.RawMessage(`{"path":"main.go"}`),
				},
			},
			Model:      "claude-sonnet-4-20250514",
			StopReason: "tool_use",
			Usage:      apiUsage{InputTokens: 20, OutputTokens: 15},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	tools := []tool.Tool{
		{
			Name:        "read_file",
			Description: "Read the contents of a file",
			Parameters:  tool.NewParameterSchema(json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`)),
		},
	}

	client := New(testConfig(srv.URL))
	result, err := client.SendMessage(context.Background(), []ports.LLMMessage{
		{Role: ports.RoleUser, Content: "Read main.go"},
	}, tools, ports.LLMOptions{})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.FinishReason != ports.FinishToolCalls {
		t.Errorf("expected tool_calls finish reason, got %s", result.FinishReason)
	}
	if len(result.ToolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(result.ToolCalls))
	}
	tc := result.ToolCalls[0]
	if tc.ID != "toolu_abc123" {
		t.Errorf("unexpected tool call ID: %s", tc.ID)
	}
	if tc.Name != "read_file" {
		t.Errorf("unexpected tool call name: %s", tc.Name)
	}
}

func TestSendMessage_ToolResultMessages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req messagesRequest
		json.NewDecoder(r.Body).Decode(&req)

		// After assistant+tool messages, there should be 3 messages:
		// user, assistant (with tool_use), user (with tool_result)
		if len(req.Messages) != 3 {
			t.Errorf("expected 3 messages, got %d", len(req.Messages))
		}

		// Last message should be user with tool_result
		last := req.Messages[2]
		if last.Role != "user" {
			t.Errorf("expected user role for tool result, got %s", last.Role)
		}
		if len(last.Content) != 1 {
			t.Fatalf("expected 1 content block, got %d", len(last.Content))
		}
		if last.Content[0].Type != "tool_result" {
			t.Errorf("expected tool_result type, got %s", last.Content[0].Type)
		}
		if last.Content[0].ToolUseID != "toolu_abc123" {
			t.Errorf("unexpected tool_use_id: %s", last.Content[0].ToolUseID)
		}

		resp := messagesResponse{
			ID:   "msg_789",
			Type: "message",
			Role: "assistant",
			Content: []contentBlock{
				{Type: "text", Text: "Done."},
			},
			StopReason: "end_turn",
			Usage:      apiUsage{InputTokens: 40, OutputTokens: 10},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client := New(testConfig(srv.URL))
	messages := []ports.LLMMessage{
		{Role: ports.RoleUser, Content: "Read main.go"},
		{
			Role:    ports.RoleAssistant,
			Content: "",
			ToolCalls: []ports.LLMToolCall{
				{ID: "toolu_abc123", Name: "read_file", Arguments: json.RawMessage(`{"path":"main.go"}`)},
			},
		},
		{Role: ports.RoleTool, ToolCallID: "toolu_abc123", Content: "file contents here"},
	}

	result, err := client.SendMessage(context.Background(), messages, nil, ports.LLMOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Content != "Done." {
		t.Errorf("unexpected content: %s", result.Content)
	}
}

func TestSendMessage_RetryOn429(t *testing.T) {
	var attempts atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n <= 2 {
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte(`{"type":"error","error":{"type":"rate_limit_error","message":"rate limited"}}`))
			return
		}

		resp := messagesResponse{
			ID:   "msg_retry",
			Type: "message",
			Role: "assistant",
			Content: []contentBlock{
				{Type: "text", Text: "Success after retry"},
			},
			StopReason: "end_turn",
			Usage:      apiUsage{InputTokens: 5, OutputTokens: 5},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client := New(testConfig(srv.URL))
	result, err := client.SendMessage(context.Background(), []ports.LLMMessage{
		{Role: ports.RoleUser, Content: "Hello"},
	}, nil, ports.LLMOptions{})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Content != "Success after retry" {
		t.Errorf("unexpected content: %s", result.Content)
	}
	if attempts.Load() != 3 {
		t.Errorf("expected 3 attempts, got %d", attempts.Load())
	}
}

func TestSendMessage_ErrorResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(apiError{
			Type: "error",
			Error: struct {
				Type    string `json:"type"`
				Message string `json:"message"`
			}{
				Type:    "invalid_request_error",
				Message: "invalid model",
			},
		})
	}))
	defer srv.Close()

	client := New(testConfig(srv.URL))
	_, err := client.SendMessage(context.Background(), []ports.LLMMessage{
		{Role: ports.RoleUser, Content: "Hello"},
	}, nil, ports.LLMOptions{Model: "nonexistent"})

	if err == nil {
		t.Fatal("expected error")
	}
}

func TestSendMessage_ContextTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		json.NewEncoder(w).Encode(messagesResponse{})
	}))
	defer srv.Close()

	cfg := testConfig(srv.URL)
	cfg.Timeout = 10 * time.Second
	cfg.MaxRetries = 0
	client := New(cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	_, err := client.SendMessage(ctx, []ports.LLMMessage{
		{Role: ports.RoleUser, Content: "Hello"},
	}, nil, ports.LLMOptions{})

	if err == nil {
		t.Fatal("expected error from context timeout")
	}
}

func TestSendMessage_PromptTooLong_NoRetry(t *testing.T) {
	var attempts atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(apiError{
			Type: "error",
			Error: struct {
				Type    string `json:"type"`
				Message string `json:"message"`
			}{
				Type:    "invalid_request_error",
				Message: "prompt is too long: 250000 tokens > 200000 maximum",
			},
		})
	}))
	defer srv.Close()

	client := New(testConfig(srv.URL))
	_, err := client.SendMessage(context.Background(), []ports.LLMMessage{
		{Role: ports.RoleUser, Content: "Hello"},
	}, nil, ports.LLMOptions{})

	if err == nil {
		t.Fatal("expected error")
	}
	if attempts.Load() != 1 {
		t.Errorf("prompt-too-long should not retry, got %d attempts", attempts.Load())
	}
}

func TestSendMessage_CostPopulated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := messagesResponse{
			ID:   "msg_cost",
			Type: "message",
			Role: "assistant",
			Content: []contentBlock{
				{Type: "text", Text: "hi"},
			},
			Model:      "claude-sonnet-4-20250514",
			StopReason: "end_turn",
			Usage:      apiUsage{InputTokens: 1000, OutputTokens: 500},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client := New(testConfig(srv.URL))
	result, err := client.SendMessage(context.Background(), []ports.LLMMessage{
		{Role: ports.RoleUser, Content: "Hello"},
	}, nil, ports.LLMOptions{})

	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	// (1000/1M * 3.00) + (500/1M * 15.00) = 0.003 + 0.0075 = 0.0105
	if result.Usage.CostUSD < 0.008 || result.Usage.CostUSD > 0.015 {
		t.Errorf("unexpected cost: %f", result.Usage.CostUSD)
	}
}
