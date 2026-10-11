package openaicompat

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
)

// ChatResponse is the aggregated result of an OpenAI-compatible chat completion stream.
type ChatResponse struct {
	ID      string
	Model   string
	Choices []ChatChoice
	Usage   ChatUsage
}

type ChatChoice struct {
	Index        int
	Message      ChatMessage
	FinishReason string
}

type ChatMessage struct {
	Role             string
	Content          string
	ReasoningContent string
	ToolCalls        []ChatToolCall
}

type ChatToolCall struct {
	ID       string
	Type     string
	Function ChatToolCallObject
}

type ChatToolCallObject struct {
	Name      string
	Arguments string
}

type ChatUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
	// DeepSeek reports prompt-cache activity at the top level.
	PromptCacheHitTokens  int `json:"prompt_cache_hit_tokens"`
	PromptCacheMissTokens int `json:"prompt_cache_miss_tokens"`
	// OpenAI reports it under prompt_tokens_details.
	PromptTokensDetails struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
}

// StreamOptions asks an OpenAI-compatible server for the usage of a streamed
// completion. Without include_usage neither OpenAI nor DeepSeek sends it, and
// a streamed turn reports zero tokens.
type StreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

// UsageStreamOptions is the StreamOptions every streamed request sends.
var UsageStreamOptions = &StreamOptions{IncludeUsage: true}

type streamChunk struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Choices []struct {
		Index int `json:"index"`
		Delta struct {
			Role             string `json:"role"`
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
			ToolCalls        []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *ChatUsage `json:"usage"`
}

type toolCallAcc struct {
	id        string
	typ       string
	name      string
	arguments strings.Builder
	announced bool
}

// StreamCallbacks are optional hooks while parsing a chat completion stream.
type StreamCallbacks struct {
	OnContentDelta    func(delta string) error
	OnToolCallStarted func(id, name string) error
}

// ParseChatCompletionStream reads SSE chunks from r, invokes callbacks for
// content deltas and the first sighting of each tool call id+name, and returns
// the aggregated completion response.
func ParseChatCompletionStream(r io.Reader, cb StreamCallbacks) (ChatResponse, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	var (
		respID    string
		model     string
		content   strings.Builder
		reasoning strings.Builder
		finish    string
		usage     ChatUsage
		toolAcc   = make(map[int]*toolCallAcc)
	)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			break
		}

		var chunk streamChunk
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			return ChatResponse{}, fmt.Errorf("openaicompat: decode stream chunk: %w", err)
		}
		if chunk.ID != "" {
			respID = chunk.ID
		}
		if chunk.Model != "" {
			model = chunk.Model
		}
		if chunk.Usage != nil {
			usage = *chunk.Usage
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		choice := chunk.Choices[0]
		if choice.FinishReason != "" {
			finish = choice.FinishReason
		}
		if choice.Delta.ReasoningContent != "" {
			reasoning.WriteString(choice.Delta.ReasoningContent)
		}
		if choice.Delta.Content != "" {
			content.WriteString(choice.Delta.Content)
			if cb.OnContentDelta != nil {
				if err := cb.OnContentDelta(choice.Delta.Content); err != nil {
					return ChatResponse{}, err
				}
			}
		}
		for _, tc := range choice.Delta.ToolCalls {
			acc, ok := toolAcc[tc.Index]
			if !ok {
				acc = &toolCallAcc{}
				toolAcc[tc.Index] = acc
			}
			if tc.ID != "" {
				acc.id = tc.ID
			}
			if tc.Type != "" {
				acc.typ = tc.Type
			}
			if tc.Function.Name != "" {
				acc.name = tc.Function.Name
			}
			if tc.Function.Arguments != "" {
				acc.arguments.WriteString(tc.Function.Arguments)
			}
			if !acc.announced && acc.id != "" && acc.name != "" && cb.OnToolCallStarted != nil {
				acc.announced = true
				if err := cb.OnToolCallStarted(acc.id, acc.name); err != nil {
					return ChatResponse{}, err
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return ChatResponse{}, fmt.Errorf("openaicompat: read stream: %w", err)
	}

	toolCalls := make([]ChatToolCall, 0, len(toolAcc))
	indices := make([]int, 0, len(toolAcc))
	for idx := range toolAcc {
		indices = append(indices, idx)
	}
	sort.Ints(indices)
	for _, idx := range indices {
		acc := toolAcc[idx]
		typ := acc.typ
		if typ == "" {
			typ = "function"
		}
		toolCalls = append(toolCalls, ChatToolCall{
			ID:   acc.id,
			Type: typ,
			Function: ChatToolCallObject{
				Name:      acc.name,
				Arguments: acc.arguments.String(),
			},
		})
	}

	if finish == "" && len(toolCalls) > 0 {
		finish = "tool_calls"
	}

	return ChatResponse{
		ID:    respID,
		Model: model,
		Choices: []ChatChoice{{
			Index: 0,
			Message: ChatMessage{
				Role:             "assistant",
				Content:          content.String(),
				ReasoningContent: reasoning.String(),
				ToolCalls:        toolCalls,
			},
			FinishReason: finish,
		}},
		Usage: usage,
	}, nil
}

// ParseChatCompletionStreamBytes is a test helper around ParseChatCompletionStream.
func ParseChatCompletionStreamBytes(body []byte, cb StreamCallbacks) (ChatResponse, error) {
	return ParseChatCompletionStream(bytes.NewReader(body), cb)
}
