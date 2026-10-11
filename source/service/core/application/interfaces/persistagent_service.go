package interfaces

import (
	"context"
	"time"

	"naokiagents/services/agentruntime/tools/unit"
)

// PersistAgentService analyzes a dirty workspace and decides what to commit,
// ignore, or reject — then commit+pushes when safe. Invoked synchronously at
// the end of a session turn before DONE.
type PersistAgentService interface {
	Run(ctx context.Context, in PersistAgentInput) (PersistAgentResult, error)
}

// PersistAgentInput scopes one persist run against a single environment workspace.
type PersistAgentInput struct {
	Pod           unit.Executor
	WorkspacePath string
	Timeout       time.Duration // 0 → service default
	// Model is the turn's strict-routing id (provider/model).
	// Resolution: service Model override → this → service DefaultModel.
	Model string
	// Metering attribution (optional; empty → unattributed persist_agent run).
	OrganizationID string
	ProjectID      string
	AccountID      string
	TicketID       string
	// ThreadID is optional context from the session turn; metering uses TicketID
	// (plate=ticket), not the chat thread plate, so persist cost does not inflate chat.
	ThreadID string
	// RefreshRemoteURL mints a fresh clone URL before push. Required for sessions
	// longer than the GitHub installation token TTL (~1h).
	RefreshRemoteURL func(ctx context.Context) (cloneURL string, err error)
}

// PersistAgentAction is the terminal decision of one persist run.
type PersistAgentAction string

const (
	PersistActionCommit PersistAgentAction = "commit"
	PersistActionReject PersistAgentAction = "reject"
	PersistActionSkip   PersistAgentAction = "skip"
	PersistActionFailed PersistAgentAction = "failed"
)

// PersistAgentResult is the outcome of PersistAgentService.Run.
// Run returns a non-nil error only for unexpected infrastructure failures;
// ActionFailed carries a soft failure with Failure set and a nil error.
type PersistAgentResult struct {
	Action        PersistAgentAction
	CommitMessage string
	CommitSHA     string
	Branch        string
	IgnoreAdded   []string
	RejectReason  string
	Failure       string
}
