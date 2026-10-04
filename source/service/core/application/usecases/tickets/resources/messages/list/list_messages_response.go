package list

import (
	"naokiagents/service/core/application/interfaces"
	"time"
)

type MessageItem struct {
	ID              string
	ParentMessageID *string
	AccountID       *string // the human who wrote the row, when one did
	AgentID         *string
	Author          string
	Message         string
	Kind            string
	ToolCallID      *string
	ToolName        *string
	ToolCalls       []MessageToolCallItem
	Attachments     []AttachmentItem
	Significance    string
	CreatedAt       time.Time
}

type AttachmentItem struct {
	ObjectID    string
	ContentType string
	Purpose     string
	SignedURL   string
}

// MessageToolCallItem is the public (non-sensitive) view of an assistant tool call.
type MessageToolCallItem struct {
	ID           string
	Name         string
	HumanPreview string
	Position     int
	// Interaction is set for public interactive tools (naoki_ask_user).
	Interaction *MessageInteraction
}

// MessageInteraction is the UI-safe subset of interactive tool arguments.
type MessageInteraction struct {
	Kind        string
	Question    string
	Options     []string
	AllowCustom bool
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []MessageItem
	Total int
}
