package deepseek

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
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("unexpected auth header: %s", r.Header.Get("Authorization"))
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected content type: %s", r.Header.Get("Content-Type"))
		}

		var req chatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}

		if req.Model != "deepseek-chat" {
			t.Errorf("expected model deepseek-chat, got %s", req.Model)
		}
		if len(req.Messages) != 2 {
			t.Errorf("expected 2 messages, got %d", len(req.Messages))
		}
		if req.Stream {
			t.Error("expected stream=false")
		}

		resp := chatResponse{
			ID:    "chatcmpl-123",
			Model: "deepseek-chat",
			Choices: []chatChoice{
				{
					Index: 0,
					Message: chatMessage{
						Role:    "assistant",
						Content: "Hello! How can I help?",
					},
					FinishReason: "stop",
				},
			},
			Usage: chatUsage{
				PromptTokens:     10,
				CompletionTokens: 8,
				TotalTokens:      18,
			},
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
	if len(result.ToolCalls) != 0 {
		t.Errorf("expected no tool calls, got %d", len(result.ToolCalls))
	}
}

func TestSendMessage_WithToolCalls(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req chatRequest
		json.NewDecoder(r.Body).Decode(&req)

		if len(req.Tools) != 1 {
			t.Errorf("expected 1 tool, got %d", len(req.Tools))
		}
		if req.Tools[0].Function.Name != "read_file" {
			t.Errorf("unexpected tool name: %s", req.Tools[0].Function.Name)
		}

		resp := chatResponse{
			ID:    "chatcmpl-456",
			Model: "deepseek-chat",
			Choices: []chatChoice{
				{
					Index: 0,
					Message: chatMessage{
						Role:    "assistant",
						Content: "",
						ToolCalls: []chatToolCall{
							{
								ID:   "call_abc123",
								Type: "function",
								Function: chatFunction{
									Name:      "read_file",
									Arguments: `{"path":"main.go"}`,
								},
							},
						},
					},
					FinishReason: "tool_calls",
				},
			},
			Usage: chatUsage{PromptTokens: 20, CompletionTokens: 15, TotalTokens: 35},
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
	if tc.ID != "call_abc123" {
		t.Errorf("unexpected tool call ID: %s", tc.ID)
	}
	if tc.Name != "read_file" {
		t.Errorf("unexpected tool call name: %s", tc.Name)
	}

	var args map[string]string
	if err := json.Unmarshal(tc.Arguments, &args); err != nil {
		t.Fatalf("unmarshal arguments: %v", err)
	}
	if args["path"] != "main.go" {
		t.Errorf("unexpected path argument: %s", args["path"])
	}
}

func TestSendMessage_ToolResultMessages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req chatRequest
		json.NewDecoder(r.Body).Decode(&req)

		// Verify tool result message is mapped correctly
		var toolMsg *chatMessage
		for i := range req.Messages {
			if req.Messages[i].Role == "tool" {
				toolMsg = &req.Messages[i]
				break
			}
		}
		if toolMsg == nil {
			t.Error("expected a tool message in request")
		} else {
			if toolMsg.ToolCallID != "call_abc123" {
				t.Errorf("unexpected tool_call_id: %s", toolMsg.ToolCallID)
			}
			if toolMsg.Content != "file contents here" {
				t.Errorf("unexpected tool content: %s", toolMsg.Content)
			}
		}

		// Also verify assistant message with tool calls
		var assistantMsg *chatMessage
		for i := range req.Messages {
			if req.Messages[i].Role == "assistant" {
				assistantMsg = &req.Messages[i]
				break
			}
		}
		if assistantMsg != nil && len(assistantMsg.ToolCalls) != 1 {
			t.Errorf("expected 1 tool call in assistant message, got %d", len(assistantMsg.ToolCalls))
		}

		resp := chatResponse{
			ID:    "chatcmpl-789",
			Model: "deepseek-chat",
			Choices: []chatChoice{
				{Message: chatMessage{Role: "assistant", Content: "Done."}, FinishReason: "stop"},
			},
			Usage: chatUsage{TotalTokens: 50},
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
				{ID: "call_abc123", Name: "read_file", Arguments: json.RawMessage(`{"path":"main.go"}`)},
			},
		},
		{Role: ports.RoleTool, ToolCallID: "call_abc123", Content: "file contents here"},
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
			w.Write([]byte(`{"error":{"message":"rate limited"}}`))
			return
		}

		resp := chatResponse{
			ID:    "chatcmpl-retry",
			Model: "deepseek-chat",
			Choices: []chatChoice{
				{Message: chatMessage{Role: "assistant", Content: "Success after retry"}, FinishReason: "stop"},
			},
			Usage: chatUsage{TotalTokens: 10},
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

func TestSendMessage_RetryOn500(t *testing.T) {
	var attempts atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(`{"error":{"message":"server error"}}`))
			return
		}

		resp := chatResponse{
			ID:    "chatcmpl-500",
			Model: "deepseek-chat",
			Choices: []chatChoice{
				{Message: chatMessage{Role: "assistant", Content: "recovered"}, FinishReason: "stop"},
			},
			Usage: chatUsage{TotalTokens: 10},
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
	if result.Content != "recovered" {
		t.Errorf("unexpected: %s", result.Content)
	}
}

func TestSendMessage_RetryAfterHeader(t *testing.T) {
	var attempts atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte(`{"error":{"message":"rate limited"}}`))
			return
		}

		resp := chatResponse{
			ID:    "chatcmpl-ra",
			Model: "deepseek-chat",
			Choices: []chatChoice{
				{Message: chatMessage{Role: "assistant", Content: "ok"}, FinishReason: "stop"},
			},
			Usage: chatUsage{TotalTokens: 5},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	client := New(testConfig(srv.URL))
	start := time.Now()
	result, err := client.SendMessage(context.Background(), []ports.LLMMessage{
		{Role: ports.RoleUser, Content: "Hello"},
	}, nil, ports.LLMOptions{})
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Content != "ok" {
		t.Errorf("unexpected: %s", result.Content)
	}
	// Retry-After: 1 second — should take at least ~1s.
	if elapsed < 800*time.Millisecond {
		t.Errorf("expected ~1s delay from Retry-After, got %v", elapsed)
	}
}

func TestSendMessage_ErrorResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(apiError{
			Error: struct {
				Message string `json:"message"`
				Type    string `json:"type"`
				Code    string `json:"code"`
			}{
				Message: "invalid model",
				Type:    "invalid_request_error",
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
	if got := err.Error(); got == "" {
		t.Error("expected non-empty error message")
	}
}

func TestSendMessage_ContextTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		json.NewEncoder(w).Encode(chatResponse{})
	}))
	defer srv.Close()

	cfg := testConfig(srv.URL)
	cfg.Timeout = 10 * time.Second // don't let http.Client timeout interfere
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
			Error: struct {
				Message string `json:"message"`
				Type    string `json:"type"`
				Code    string `json:"code"`
			}{
				Message: "This model's maximum context length is 128000 tokens",
				Type:    "invalid_request_error",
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
		resp := chatResponse{
			ID:    "chatcmpl-cost",
			Model: "deepseek-chat",
			Choices: []chatChoice{
				{Message: chatMessage{Role: "assistant", Content: "hi"}, FinishReason: "stop"},
			},
			Usage: chatUsage{
				PromptTokens:     1000,
				CompletionTokens: 500,
				TotalTokens:      1500,
			},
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
	// (1000/1M * 0.14) + (500/1M * 0.28) = 0.00028
	if result.Usage.CostUSD < 0.0001 || result.Usage.CostUSD > 0.001 {
		t.Errorf("unexpected cost: %f", result.Usage.CostUSD)
	}
}
