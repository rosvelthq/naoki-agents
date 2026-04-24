package process

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/ticket"
)

// Command is the digested input to [UseCase.Execute]. The driving
// adapter decodes job.Payload into these fields so the use case never
// depends on the queue row shape.
type Command struct {
	interfaces.UseCaseBaseCommand
	// JobID is the originating job's UUID — used as the workspace dir
	// name and as a label on every sandbox container.
	JobID string
	// TicketIDs is the decoded payload.Tickets slice.
	TicketIDs []string
}

// TicketEvaluation is the structured per-ticket output of the agent loop.
// The job runs ONE agent across all repositories of the project (the
// containers are per-repo; the reasoning is single) and emits one entry
// per ticket carried in the payload.
//
// `Verdict` is NOT produced by the LLM — it is derived from
// (Complexity, Confidence) by [ticket.DeriveVerdict] inside applyevaluation,
// so the branching rule lives in one place. We keep the raw axes here.
type TicketEvaluation struct {
	TicketID   string
	Complexity ticket.ComplexityTier
	Confidence int    // 0..100
	Summary    string // feeds downstream EXECUTION job (and the comment)
	Reasoning  string // optional trace; surfaced in the system thread
}

// Result is everything plan-04 needs to apply the evaluation: the
// structured per-ticket output plus the contextual list of repos that
// were actually inspected (for the published comment).
type Result struct {
	interfaces.UseCaseBaseResult

	// JobID echoes the originating job for downstream handlers.
	JobID string

	// Tickets is one entry per ticket in the payload — len == 1 in v1.
	Tickets []TicketEvaluation

	// RepoKeys is the "owner/name" list the agent inspected, in payload
	// order. Surfaced by the formatter so the comment can show context.
	RepoKeys []string
}
