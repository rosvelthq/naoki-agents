package deepseek

import (
	"encoding/json"

	"naokiagents/service/adapters/llmclient/openaicompat"
)

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Tools       []chatTool    `json:"tools,omitempty"`
	Temperature *float64      `json:"temperature,omitempty"`
	MaxTokens   *int          `json:"max_tokens,omitempty"`
	Stream      bool          `json:"stream"`
	// StreamOptions is set on streamed requests so the last chunk carries usage.
	StreamOptions *openaicompat.StreamOptions `json:"stream_options,omitempty"`
	Thinking      *thinkingOpt                `json:"thinking,omitempty"`
	// ChatTemplateKwargs is the Vertex MaaS reasoning switch; Vertex ignores
	// the native thinking field and reasons only with {"thinking": true}.
	ChatTemplateKwargs map[string]any `json:"chat_template_kwargs,omitempty"`
}

type thinkingOpt struct {
	Type string `json:"type"`
}

var thinkingDisabled = &thinkingOpt{Type: "disabled"}

type chatTool struct {
	Type     string       `json:"type"`
	Function chatToolFunc `json:"function"`
}

type chatToolFunc struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters"`
}

type chatMessage struct {
	Role             string         `json:"role"`
	Content          string         `json:"content"`
	ContentParts     []contentPart  `json:"-"`
	ReasoningContent string         `json:"reasoning_content"`
	ToolCalls        []chatToolCall `json:"tool_calls,omitempty"`
	ToolCallID       string         `json:"tool_call_id,omitempty"`
	Name             string         `json:"name,omitempty"`
}

type chatToolCall struct {
	ID       string             `json:"id"`
	Type     string             `json:"type"`
	Function chatToolCallObject `json:"function"`
}

type chatToolCallObject struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type chatResponse struct {
	ID      string       `json:"id"`
	Model   string       `json:"model"`
	Choices []chatChoice `json:"choices"`
	Usage   chatUsage    `json:"usage"`
}

type chatChoice struct {
	Index        int         `json:"index"`
	Message      chatMessage `json:"message"`
	FinishReason string      `json:"finish_reason"`
}

type chatUsage struct {
	PromptTokens        int `json:"prompt_tokens"`
	CompletionTokens    int `json:"completion_tokens"`
	TotalTokens         int `json:"total_tokens"`
	PromptTokensDetails *struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	PromptCacheHitTokens  int `json:"prompt_cache_hit_tokens"`
	PromptCacheMissTokens int `json:"prompt_cache_miss_tokens"`
}

type apiError struct {
	Error struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    string `json:"code"`
	} `json:"error"`
}

type contentPart struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *imageURL `json:"image_url,omitempty"`
}
type imageURL struct {
	URL string `json:"url"`
}

func (m chatMessage) MarshalJSON() ([]byte, error) {
	type message chatMessage
	if len(m.ContentParts) == 0 {
		return json.Marshal(message(m))
	}
	return json.Marshal(struct {
		message
		Content []contentPart `json:"content"`
	}{message: message(m), Content: m.ContentParts})
}
