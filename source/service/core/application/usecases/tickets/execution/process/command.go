package process

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
)

// Command is the digested input to [UseCase.Execute]. The driving
// adapter decodes job.Payload (reused from the evaluation Payload
// shape — Tickets[0] is the target ticket, SummaryRef points at the
// originating ticket_evaluations row) into these fields.
type Command struct {
	interfaces.UseCaseBaseCommand

	// JobID is the originating EXECUTION job UUID. Stored on the
	// ticket_executions row and used as a sandbox label.
	JobID string

	// TicketID identifies the ticket whose plan this attempt
	// implements.
	TicketID string

	// EvaluationRef is the ticket_evaluations.id of the
	// MEDIUM_OR_LOWER verdict that enqueued this job. Optional: when
	// nil the loop runs without the prior summary in its system
	// prompt (the v1 ticket title + description still anchor it).
	EvaluationRef *string
}

// Result is everything apply (Phase EF) and publish (Phase EG) need to
// persist the attempt and open PRs. The Attempt row was already
// inserted in StatusRunning by the process step; apply transitions it
// to a terminal status using the same ID and writes the per-repo
// outcomes into the child table.
type Result struct {
	interfaces.UseCaseBaseResult

	// JobID echoes the originating job for downstream handlers.
	JobID string

	// Attempt is the ticket_executions row produced by this run. Loop-
	// level only (status, counters, cost, timing). Per-repo outputs
	// (branch, SHAs, diff, PR) live on Outcomes.
	Attempt ticketexecution.Attempt

	// Outcomes is the per-repo result bundle, one entry per project
	// repo the attempt touched. Empty when a pre-flight gate failed
	// before any container was spun up.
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

// WorkspacePublishRoute is the VCS routing for one workspace outcome —
// what publish needs to open the PR against the right repo. Lives on
// process.Result rather than on the outcome (a domain entity) because
// installation identifiers and base branches are runtime concerns.
type WorkspacePublishRoute struct {
	// RepoKey is the "owner/name" full name used in PR URLs and logs.
	RepoKey string
	// BaseBranch is the repo's default branch — the PR's base.
	BaseBranch string
	// InstallationID is the provider-native installation id used to
	// mint a [output.VCSProvider] for this repo.
	InstallationID string
}
