package interfaces

import "context"

// SessionStateKeeperService keeps where an interactive session stands — its
// title, a plain summary, what is done, pending, decided and tried — current
// after every turn. It works outside the turn: the turn never waits for it and
// never fails because of it.
type SessionStateKeeperService interface {
	// Keep schedules the state update for one finished turn and returns at
	// once. Errors are logged, never returned.
	Keep(ctx context.Context, turn SessionStateTurn)
}

// SessionStateTurn is what the keeper reads about one finished turn.
type SessionStateTurn struct {
	OrganizationID string
	ProjectID      string
	TicketID       string
	// ThreadID is the session's CHAT thread: where the state event is stored.
	ThreadID string
	// TurnID is the turn this state summarizes.
	TurnID    string
	AccountID string
	// Model is the turn's model, the fallback when the keeper has none of its
	// own configured.
	Model        string
	StopReason   string
	UserMessage  string
	FinalMessage string
	ToolCalls    []SessionStateToolCall
	// PersistNote is what the platform added after the turn (commits, PRs).
	PersistNote string
}

// SessionStateToolCall is one tool call of the turn: its name and the human
// preview (a path, a command).
type SessionStateToolCall struct {
	Name    string
	Preview string
}
