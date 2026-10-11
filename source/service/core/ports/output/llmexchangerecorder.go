package output

import (
	"context"
	"time"
)

// LLMExchange is one SendMessage to a provider, kept for traceability.
//
// Threads record what the agent decided; they do not record what the model was
// asked or what it answered before the loop parsed it. When a run goes wrong
// the difference matters: a bad answer, a prompt that lost a tool, a model
// substituted upstream and a provider that returned a refusal all look the same
// from the thread. This is the exchange the thread cannot show.
//
// It carries no conversation bodies. The messages are already persisted as
// thread messages, and copying them here would duplicate user content into a
// second store with its own lifetime. What is kept is the shape of the request
// (how many messages, how large, which tools travelled, the system prompt that
// is otherwise invisible) and the response as it arrived.
type LLMExchange struct {
	OrganizationID string
	// ThreadID ties the exchange to the conversation it belongs to, so a trace
	// can be read next to the thread a person is actually looking at.
	ThreadID  string
	TurnID    string
	Iteration int

	// RequestedModel is what the caller asked for; ServedModel is what the
	// provider says answered. They differ when a gateway or the provider
	// substitutes, which is invisible from the thread and changes both cost and
	// behaviour.
	RequestedModel string
	ServedModel    string
	ReasoningLevel string

	// SystemPrompt is the instruction the agent ran under. It is assembled at
	// runtime from the agent, the project and the skills in play, so the same
	// question can get different answers on different days with nothing in the
	// thread to show why.
	SystemPrompt string
	// ToolNames are the schemas offered on this call, in the order sent. A tool
	// missing from this list is a tool the model could not have called.
	ToolNames []string
	// MessageCount and RequestBytes size the request without copying it.
	MessageCount int
	RequestBytes int

	// Content and ReasoningContent are the raw answer. ReasoningContent is the
	// part the thread never shows and the most useful when an answer is wrong
	// for a reason the final text does not explain.
	Content          string
	ReasoningContent string
	FinishReason     string
	ToolCallNames    []string

	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	LLMElapsed       time.Duration

	// Error is the provider's own failure text when the call did not return,
	// bounded but not scrubbed. The usage tables keep a stable marker instead,
	// because a billing row has no business holding provider prose; a trace is
	// the opposite case — "it failed" is exactly the answer that explains
	// nothing. What makes keeping it acceptable is where it goes: a
	// service-role-only store whose rows expire.
	Error string

	StartedAt time.Time
}

// LLMExchangeRecorder persists exchanges for traceability.
//
// Implementations are expected to be ephemeral: an exchange carries a system
// prompt and a raw model answer, which is the most sensitive material the loop
// handles and the least useful once an incident is closed. A recorder that
// keeps them forever turns a debugging aid into a liability, so retention is
// the implementation's responsibility, not the caller's.
//
// Recording is best-effort by contract. A trace that fails must never fail the
// run it is tracing — the decorator logs and moves on.
type LLMExchangeRecorder interface {
	// RecordExchange persists one exchange. Called once per LLM call, after the
	// call returns, outside the request's cancellation so a cancelled run still
	// leaves the trace that explains why it was cancelled.
	RecordExchange(ctx context.Context, ex LLMExchange) error
}

// LLMExchangeReader reads back what a recorder stored.
//
// It is deliberately a second interface. Recording is on the agent loop's hot
// path and must stay as small as the loop needs; reading is an operator surface
// with its own tenancy argument, and nothing on the write side should be able
// to read. A store that only writes can implement the recorder alone.
type LLMExchangeReader interface {
	// ListExchangesByThread returns the surviving exchanges of one thread,
	// oldest first, scoped to the organization that owns it. Expired rows are
	// excluded: a trace that has aged out reads as absent, never as an error.
	ListExchangesByThread(ctx context.Context, organizationID, threadID string, limit int) ([]LLMExchange, error)
}

// LLMExchangeSweeper enforces the ephemerality the recorder's contract promises.
//
// An expiry column alone only hides a row from the reader; the row itself stays
// until something deletes it. That gap is the whole difference between a store
// that is ephemeral and one that merely reads as if it were, so the sweep is
// part of the contract and not an implementation detail.
type LLMExchangeSweeper interface {
	// DeleteExpired removes every exchange past its expiry and reports how many
	// went. It is idempotent: a sweep that finds nothing is a successful sweep.
	DeleteExpired(ctx context.Context) (int64, error)
}
