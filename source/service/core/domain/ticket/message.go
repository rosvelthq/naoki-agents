package ticket

import "time"

type Author string

const (
	AuthorUser   Author = "USER"
	AuthorAgent  Author = "AGENT"
	AuthorSystem Author = "SYSTEM"
)

// Significance marks whether a message returns attention to the user (TURN)
// or is intermediate agent-loop work (LOOP, collapsed by default in the UI).
// TURN doubles as the notification rule: LOOP never notifies.
type Significance string

const (
	SignificanceTurn Significance = "TURN"
	SignificanceLoop Significance = "LOOP"
)

// MessageKind is the typed row shape (L-MSG: no JSON envelope in message).
type MessageKind string

const (
	MessageKindProse      MessageKind = "prose"
	MessageKindAssistant  MessageKind = "assistant"
	MessageKindToolResult MessageKind = "tool_result"
)

// MessageToolCall is one assistant tool invocation stored in tkt_message_tool_calls.
// Arguments are for LLM rehydrate (may be sensitive); HumanPreview is UI-safe.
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
	ParentMessageID *string // nil = top-level; max depth 1 (app + DB tkt_messages_validate_parent)
	AccountID       *string
	AgentID         *string // set when Author=AGENT
	Author          Author
	// Message is the human-facing body (column "message") — never a JSON envelope.
	Message string
	Kind    MessageKind // empty defaults to prose on insert
	// LLMContent is the full payload for session/agentic rehydrate (tool results).
	// Nil/empty → Decode uses Message.
	LLMContent *string
	ToolCallID *string // set when Kind=tool_result
	ToolName   *string
	ToolCalls  []MessageToolCall // set when Kind=assistant and tools were invoked
	Significance Significance // empty defaults to TURN on insert
	CreatedAt    time.Time
}

// RehydrateContent returns the LLM-facing content.
func (m Message) RehydrateContent() string {
	if m.LLMContent != nil && *m.LLMContent != "" {
		return *m.LLMContent
	}
	return m.Message
}
