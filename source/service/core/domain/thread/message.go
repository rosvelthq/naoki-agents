package thread

import "time"

type Author string

const (
	AuthorUser   Author = "USER"
	AuthorAgent  Author = "AGENT"
	AuthorSystem Author = "SYSTEM"
)

type Significance string

const (
	SignificanceTurn Significance = "TURN"
	SignificanceLoop Significance = "LOOP"
)

type MessageKind string

const (
	MessageKindProse      MessageKind = "prose"
	MessageKindAssistant  MessageKind = "assistant"
	MessageKindToolResult MessageKind = "tool_result"
)

type MessageToolCall struct {
	ToolCallID   string
	Name         string
	Arguments    string
	HumanPreview string
	Position     int
}

type Message struct {
	ID              string
	OrganizationID  string
	ThreadID        string
	ParentMessageID *string
	AccountID       *string
	AgentID         *string
	Author          Author
	Message         string
	Kind            MessageKind
	LLMContent      *string
	ToolCallID      *string
	ToolName        *string
	ToolCalls       []MessageToolCall
	Significance    Significance
	CreatedAt       time.Time
}

func (m Message) RehydrateContent() string {
	if m.LLMContent != nil && *m.LLMContent != "" {
		return *m.LLMContent
	}
	return m.Message
}
