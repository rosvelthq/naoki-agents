package process

import (
	"naokiagents/service/core/application/interfaces"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
)

// Response is everything apply and publish need to persist the attempt and
// open PRs. The Attempt is synthesized in process; apply writes it as JSON
// on tkt_events (Kind=EXECUTED) together with Outcomes.
type Response struct {
	interfaces.UseCaseBaseResponse

	JobID string

	// Attempt is the in-memory execution run (loop-level counters and status).
	// Durable storage: tkt_events EXECUTED payload (L-EXEC-02).
	Attempt ticketexecution.Attempt

	// Outcomes is the per-repo result bundle, one entry per project
	// repo the attempt touched. Empty when a pre-flight gate failed
	// before any environment was spun up.
	Outcomes []ticketexecution.WorkspaceOutcome

	// PublishRoutes positionally aligns with Outcomes. Each entry
	// carries the VCS routing needed to open the PR for that
	// outcome's repo (owner/name short-key, base branch, installation
	// rid). Empty when no outcomes were produced.
	PublishRoutes []WorkspacePublishRoute

	// FinalMessage is the agent's last assistant message, used as the
	// PR body / tracker comment seed.
	FinalMessage string

	// TicketPurpose is copied from the resolved ticket so the worker
	// handler can apply the empty-diff SUCCEEDED vs FAILED rule without
	// re-fetching.
	TicketPurpose ticket.Purpose
}

// WorkspacePublishRoute is the VCS routing for one workspace outcome (process phase).
type WorkspacePublishRoute = proclib.PublishRoute
