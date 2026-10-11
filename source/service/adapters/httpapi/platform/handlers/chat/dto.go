package chat

import (
	"encoding/json"
	"time"
)

type conversationDTO struct {
	ID             string     `json:"id"`
	OrganizationID string     `json:"organizationId"`
	Title          *string    `json:"title"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	ArchivedAt     *time.Time `json:"archived_at,omitempty"`
}

type listConversationsResponse struct {
	Conversations []conversationDTO `json:"conversations"`
}

type createConversationRequest struct {
	Title *string `json:"title"`
}

type updateConversationRequest struct {
	Title    *string `json:"title"`
	Archived *bool   `json:"archived"`
}

type sendMessageRequest struct {
	Content       string   `json:"content"`
	Model         string   `json:"model"`
	Mode          string   `json:"mode"`
	AttachmentIDs []string `json:"attachmentIds,omitempty"`
}

type messageDTO struct {
	ID             string          `json:"id"`
	OrganizationID string          `json:"organizationId"`
	Position       int64           `json:"position"`
	Role           string          `json:"role"`
	AccountID      *string         `json:"account_id,omitempty"`
	Content        json.RawMessage `json:"content"`
	CreatedAt      time.Time       `json:"created_at"`
	Interrupted    bool            `json:"interrupted"`
}

type listMessagesResponse struct {
	Messages []messageDTO `json:"messages"`
}

type exchangeDTO struct {
	ThreadID         string    `json:"threadId"`
	TurnID           string    `json:"turnId"`
	Iteration        int       `json:"iteration"`
	RequestedModel   string    `json:"requestedModel"`
	ServedModel      string    `json:"servedModel"`
	ReasoningLevel   string    `json:"reasoningLevel"`
	SystemPrompt     string    `json:"systemPrompt"`
	ToolNames        []string  `json:"toolNames"`
	MessageCount     int       `json:"messageCount"`
	RequestBytes     int       `json:"requestBytes"`
	Content          string    `json:"content"`
	ReasoningContent string    `json:"reasoningContent"`
	FinishReason     string    `json:"finishReason"`
	ToolCallNames    []string  `json:"toolCallNames"`
	PromptTokens     int       `json:"promptTokens"`
	CompletionTokens int       `json:"completionTokens"`
	TotalTokens      int       `json:"totalTokens"`
	LLMElapsedMS     int64     `json:"llmElapsedMs"`
	Error            string    `json:"error"`
	StartedAt        time.Time `json:"startedAt"`
}

type listExchangesResponse struct {
	Exchanges []exchangeDTO `json:"exchanges"`
}
