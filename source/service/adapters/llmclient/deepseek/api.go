package deepseek

// HTTP wire types — subset of the OpenAI-compatible DeepSeek chat API.
// Tool-call fields from the legacy adapter are intentionally dropped:
// the new LLMClient port is single-turn completion only.

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature *float64      `json:"temperature,omitempty"`
	MaxTokens   *int          `json:"max_tokens,omitempty"`
	Stream      bool          `json:"stream"`
	// Thinking controls v4-series reasoning mode. v4-pro defaults to
	// "enabled" which can take 60–120s+ per call; for our structured-
	// YAML drafting workloads we always send "disabled" so the call
	// returns in seconds.
	Thinking *thinkingOpt `json:"thinking,omitempty"`
}

type thinkingOpt struct {
	Type string `json:"type"`
}

// thinkingDisabled is the request fragment that switches v4-series
// models off their default thinking mode.
var thinkingDisabled = &thinkingOpt{Type: "disabled"}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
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
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type apiError struct {
	Error struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    string `json:"code"`
	} `json:"error"`
}
