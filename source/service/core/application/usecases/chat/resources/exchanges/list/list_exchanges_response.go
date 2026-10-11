package list

import (
	"time"

	"naokiagents/service/core/application/interfaces"
)

type ExchangeItem struct {
	ThreadID         string
	TurnID           string
	Iteration        int
	RequestedModel   string
	ServedModel      string
	ReasoningLevel   string
	SystemPrompt     string
	ToolNames        []string
	MessageCount     int
	RequestBytes     int
	Content          string
	ReasoningContent string
	FinishReason     string
	ToolCallNames    []string
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	LLMElapsedMS     int64
	Error            string
	StartedAt        time.Time
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []ExchangeItem
}
