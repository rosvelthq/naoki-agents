package conversations

import (
	"encoding/json"
	"fmt"
	"time"
)

// Type is what a row in a thread is. It replaces the old author + kind +
// chat_role + significance columns: who wrote a row is AccountID/AgentID, not
// its type.
//
// One LLM response is ONE assistant row, with its reasoning and its tool
// calls inside the payload — the unit all three reference stores keep
// (Cursor: one blob per message; Claude Code: records grouped by message id).
// Tool results are their own rows: they arrive later, may never arrive, and
// may be written by a human (the answer to an ask).
type Type string

const (
	TypeUser       Type = "user"
	TypeAssistant  Type = "assistant"
	TypeToolResult Type = "tool_result"
	TypeEvent      Type = "event"
)

// Valid reports whether t is one of the four row types.
func (t Type) Valid() bool {
	switch t {
	case TypeUser, TypeAssistant, TypeToolResult, TypeEvent:
		return true
	}
	return false
}

// Message is one row of a thread. Rows of one agent turn share a TurnID.
type Message struct {
	OrganizationID string
	ID             string
	ThreadID       string
	// Position is the order in the thread's history: the order in which rows
	// entered what the agent sees, assigned under the thread's row lock, so it
	// is total and collision-free. Nil means queued: the row exists but is not
	// part of the history yet.
	Position *int64
	// PublishedAt is when the row entered the history. It is set exactly when
	// Position is (the database enforces it). Order comes from Position, never
	// from a timestamp: rows written in one transaction share now().
	PublishedAt *time.Time
	Type        Type
	AccountID   *string
	// AgentID is the catalog agent that produced the row. Nil on an agent
	// row means the platform's own agent, which has no org_agents entry.
	AgentID *string
	// ParentMessageID makes the row a one-level reply (DISCUSSION and
	// SYSTEM threads only; the database enforces both rules).
	ParentMessageID *string
	TurnID          *string
	// ToolCallID is set on tool results: it names the call, inside the
	// nearest preceding assistant row, that this row answers. Call ids are
	// unique within one response, not within a thread (providers reuse them).
	ToolCallID *string
	Payload    Payload
	// RedactedAt is set when retention removed Payload.LLM. The row, its
	// author, its turn and Payload.View survive.
	RedactedAt *time.Time
	CreatedAt  time.Time
}

// Queued reports whether the row is not yet part of the history.
func (m Message) Queued() bool { return m.Position == nil }

// Redacted reports whether the provider-facing content was removed.
func (m Message) Redacted() bool { return m.RedactedAt != nil }

// PayloadVersion is the current shape of Payload. Readers must accept every
// version they have ever written.
const PayloadVersion = 1

// Payload holds two views of one block, in one JSON value:
//   - View is what a human may see. It is the only part that leaves the
//     service through public APIs, and it survives redaction.
//   - LLM is what the provider needs to replay the conversation (raw
//     arguments, full tool output, thought signatures). Retention deletes it.
//
// Keeping both in one column is what lets redaction be "drop one key" while
// the human view stays: after redaction View cannot be regenerated from LLM,
// so it is not a redundant copy.
type Payload struct {
	V    int             `json:"v"`
	View json.RawMessage `json:"view"`
	LLM  json.RawMessage `json:"llm,omitempty"`
}

// Views and provider payloads per type. Fields are the contract (see
// CONTRACT.md §3); add fields, never rename them.

// UserView carries no attachments: they live only in thr_message_attachments
// (signed URLs, object ids). The old chat path kept them in two places at
// once; one of the two always drifted.
type UserView struct {
	Text string `json:"text"`
	// Mentions are the agents addressed with @agent in a chat thread.
	Mentions []string `json:"mentions,omitempty"`
}

// AssistantView is the human side of one LLM response.
type AssistantView struct {
	Text string `json:"text"`
	// Phase distinguishes narration during a turn ("commentary") from the
	// turn's answer ("final"). Empty means unknown (legacy rows).
	Phase string `json:"phase,omitempty"`
	// Calls are the tool calls of this response, in order.
	Calls []CallView `json:"calls,omitempty"`
}

type CallView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Preview is the human-safe summary of the call.
	Preview string `json:"preview"`
	// Args are the call arguments as JSON with secret-looking keys redacted
	// and capped at MaxArgsViewBytes (see ArgsView). The provider-exact
	// arguments stay in the llm side.
	Args        json.RawMessage `json:"args,omitempty"`
	Interaction *Interaction    `json:"interaction,omitempty"`
}

// Interaction is the UI of an interactive tool call (naoki_ask_user).
type Interaction struct {
	Kind        string   `json:"kind"` // confirm | choice
	Question    string   `json:"question"`
	Options     []string `json:"options,omitempty"`
	AllowCustom bool     `json:"allowCustom,omitempty"`
}

// AssistantLLM is the provider side of one LLM response: what replay needs
// and retention deletes. Calls match AssistantView.Calls one to one, in order.
type AssistantLLM struct {
	Reasoning          string    `json:"reasoning,omitempty"`
	ReasoningSignature string    `json:"reasoningSignature,omitempty"`
	Calls              []CallLLM `json:"calls,omitempty"`
}

type CallLLM struct {
	ID               string          `json:"id"`
	Arguments        json.RawMessage `json:"arguments"`
	ThoughtSignature string          `json:"thoughtSignature,omitempty"`
}

type ToolResultView struct {
	// Preview is the real tool output (capped at MaxResultPreviewRunes).
	Preview string `json:"preview"`
	// Summary is the short human line of the result ("ok", a status), kept
	// when it differs from Preview so the legacy ticket projection still
	// shows it. Empty means Preview is the summary (older rows).
	Summary string `json:"summary,omitempty"`
	Error   string `json:"error,omitempty"`
	// Card is a rich, human-facing rendering of the result (a plan card, a
	// summary), as JSON. Clients used to parse it out of the raw output, which
	// /v2 does not expose; it belongs to the view.
	Card json.RawMessage `json:"card,omitempty"`
	// AnsweredBy is set when a human answered an interactive call; the row's
	// AccountID carries the same person.
	AnsweredBy string `json:"answeredBy,omitempty"`
}

type ToolResultLLM struct {
	Output string `json:"output"`
}

// EventKind names a thread event. Events replace columns and flags that used
// to describe the conversation (interrupted, significance) with rows in it.
type EventKind string

const (
	EventTurnEnded          EventKind = "turn_ended"
	EventInterruptRequested EventKind = "interrupt_requested"
	EventNudge              EventKind = "nudge"
	EventAgentSwitched      EventKind = "agent_switched"
	EventCompacted          EventKind = "compacted"
	EventForked             EventKind = "forked"
	EventSpawned            EventKind = "spawned"
	EventNotice             EventKind = "notice"
	// EventModeChanged sets the thread's mode (e.g. "plan") from its position
	// on. The current mode is derived from the last one: there is no mode
	// column to drift from the events.
	EventModeChanged EventKind = "mode_changed"
	// EventState is where a session stands after a turn, written by the
	// platform's state keeper outside the turn. The newest one is the current
	// state; the older ones are its history. It never reaches the provider.
	EventState EventKind = "state"
)

// TurnStatus is how a turn ended. Interrupted means only "a user asked to
// stop": provider errors are Failed, budget exhaustion is Completed with a
// StopReason, and a client disconnect is not an outcome at all.
type TurnStatus string

const (
	TurnCompleted   TurnStatus = "completed"
	TurnInterrupted TurnStatus = "interrupted"
	TurnFailed      TurnStatus = "failed"
)

type EventView struct {
	Kind       EventKind  `json:"kind"`
	Status     TurnStatus `json:"status,omitempty"`     // turn_ended
	StopReason string     `json:"stopReason,omitempty"` // turn_ended
	// HeadSHA is the commit (40 hex) the session branch was at when the turn
	// ended, after its changes were persisted: the point "undo to before the
	// next message" restores. Empty on turns without a workspace, on rows
	// written before it existed, and when reading the head failed.
	HeadSHA string `json:"headSha,omitempty"` // turn_ended
	// Branch is the branch HeadSHA was read on; only set with HeadSHA.
	Branch    string `json:"branch,omitempty"`    // turn_ended
	Text      string `json:"text,omitempty"`      // nudge, notice
	FromAgent string `json:"fromAgent,omitempty"` // agent_switched
	ToAgent   string `json:"toAgent,omitempty"`   // agent_switched
	Mode      string `json:"mode,omitempty"`      // mode_changed
	// ToThreadID and AtPosition are set on forked: the parent records the
	// fork it gained and the position it was cut at, so the link reads both
	// ways (the child has ForkedFromThreadID/ForkedAtPosition). AtPosition is
	// a pointer because 0 is a real cut: a fork with none of the parent's rows.
	ToThreadID string `json:"toThreadId,omitempty"` // forked
	AtPosition *int64 `json:"atPosition,omitempty"` // forked
	TicketID   string `json:"ticketId,omitempty"`   // spawned
	TicketKind string `json:"ticketKind,omitempty"` // spawned: session | ticket
	Name       string `json:"name,omitempty"`       // spawned
	// State is the session's standing after a turn; only on state.
	State *StateView `json:"state,omitempty"` // state
}

// Limits of a state event. They bound what the keeper may store and what a
// turn prompt injects, so a model that ignores its instructions cannot grow
// the row.
const (
	MaxStateTitleRunes   = 60
	MaxStateSummaryRunes = 600
	MaxStateItems        = 5
	MaxStateItemRunes    = 140
)

// StateView is the body of a state event: plain-language standing of a
// session, short enough to inject into every turn.
type StateView struct {
	// Title is the short name the session would have if nobody named it.
	Title string `json:"title,omitempty"`
	// Summary is what the session is about and where it is, in plain words.
	Summary     string   `json:"summary"`
	Done        []string `json:"done,omitempty"`
	Pending     []string `json:"pending,omitempty"`
	Decisions   []string `json:"decisions,omitempty"`
	TriedFailed []string `json:"triedFailed,omitempty"`
	// TurnID is the turn this state summarizes. The row itself carries the
	// thread's open turn, which can already be the next one.
	TurnID string `json:"turnId,omitempty"`
}

// NewPayload builds a Payload from a typed view and an optional provider part.
func NewPayload(view any, llm any) (Payload, error) {
	v, err := json.Marshal(view)
	if err != nil {
		return Payload{}, fmt.Errorf("conversations: marshal view: %w", err)
	}
	p := Payload{V: PayloadVersion, View: v}
	if llm != nil {
		l, err := json.Marshal(llm)
		if err != nil {
			return Payload{}, fmt.Errorf("conversations: marshal llm: %w", err)
		}
		p.LLM = l
	}
	return p, nil
}

// DecodeView decodes p.View into dst.
func (p Payload) DecodeView(dst any) error {
	if err := json.Unmarshal(p.View, dst); err != nil {
		return fmt.Errorf("conversations: decode view: %w", err)
	}
	return nil
}

// DecodeLLM decodes p.LLM into dst. It returns ErrRedacted when the provider
// part is gone.
func (p Payload) DecodeLLM(dst any) error {
	if len(p.LLM) == 0 {
		return ErrRedacted
	}
	if err := json.Unmarshal(p.LLM, dst); err != nil {
		return fmt.Errorf("conversations: decode llm: %w", err)
	}
	return nil
}

// ResultCard returns output unchanged when it is a JSON object whose card
// member is a string. This is the same rule used by the flat-message migration.
func ResultCard(output string) json.RawMessage {
	var object map[string]json.RawMessage
	if err := json.Unmarshal([]byte(output), &object); err != nil {
		return nil
	}
	card, ok := object["card"]
	if !ok {
		return nil
	}
	var name string
	if err := json.Unmarshal(card, &name); err != nil {
		return nil
	}
	return json.RawMessage(output)
}
