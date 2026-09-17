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
	ToolCallID       string
	Name             string
	Arguments        string
	HumanPreview     string
	Position         int
	ThoughtSignature string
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
	// PublishedAt is when the message enters agent-visible / UI transcript order.
	// Nil means not yet published (e.g. queued session inbound still pending).
	PublishedAt *time.Time
	// DeferPublish leaves published_at NULL on insert (inbound queue until claim).
	DeferPublish bool
}

func (m Message) RehydrateContent() string {
	if m.LLMContent != nil && *m.LLMContent != "" {
		return *m.LLMContent
	}
	return m.Message
}
