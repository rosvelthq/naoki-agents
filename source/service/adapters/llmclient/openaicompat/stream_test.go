package openaicompat_test

import (
	"strings"
	"testing"

	"naokiagents/service/adapters/llmclient/openaicompat"
)

func TestParseChatCompletionStream_TextDeltas(t *testing.T) {
	body := strings.Join([]string{
		`data: {"id":"cmpl-1","model":"gpt-4o","choices":[{"index":0,"delta":{"content":"Hel"},"finish_reason":null}]}`,
		``,
		`data: {"choices":[{"index":0,"delta":{"content":"lo"},"finish_reason":null}]}`,
		``,
		`data: {"choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":2,"total_tokens":12}}`,
		``,
		`data: [DONE]`,
		``,
	}, "\n")

	var deltas []string
	resp, err := openaicompat.ParseChatCompletionStreamBytes([]byte(body), openaicompat.StreamCallbacks{
		OnContentDelta: func(d string) error {
			deltas = append(deltas, d)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("ParseChatCompletionStream: %v", err)
	}
	if got := strings.Join(deltas, ""); got != "Hello" {
		t.Fatalf("deltas = %q, want Hello", got)
	}
	if resp.Choices[0].Message.Content != "Hello" {
		t.Fatalf("content = %q", resp.Choices[0].Message.Content)
	}
	if resp.Choices[0].FinishReason != "stop" {
		t.Fatalf("finish = %q", resp.Choices[0].FinishReason)
	}
	if resp.Usage.TotalTokens != 12 {
		t.Fatalf("usage tokens = %d", resp.Usage.TotalTokens)
	}
}

func TestParseChatCompletionStream_ToolCallsAnnounceEarly(t *testing.T) {
	body := strings.Join([]string{
		`data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"naoki_get_ticket","arguments":""}}]}}]}`,
		``,
		`data: {"choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"id\":\"t1\"}"}}]}}]}`,
		``,
		`data: {"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
		``,
		`data: [DONE]`,
		``,
	}, "\n")

	var announced []string
	resp, err := openaicompat.ParseChatCompletionStreamBytes([]byte(body), openaicompat.StreamCallbacks{
		OnToolCallStarted: func(id, name string) error {
			announced = append(announced, id+":"+name)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("ParseChatCompletionStream: %v", err)
	}
	if len(announced) != 1 || announced[0] != "call_1:naoki_get_ticket" {
		t.Fatalf("announced = %#v, want early id+name once", announced)
	}
	calls := resp.Choices[0].Message.ToolCalls
	if len(calls) != 1 {
		t.Fatalf("tool calls = %d", len(calls))
	}
	if calls[0].ID != "call_1" || calls[0].Function.Name != "naoki_get_ticket" {
		t.Fatalf("unexpected call: %+v", calls[0])
	}
	if calls[0].Function.Arguments != `{"id":"t1"}` {
		t.Fatalf("args = %q", calls[0].Function.Arguments)
	}
}
