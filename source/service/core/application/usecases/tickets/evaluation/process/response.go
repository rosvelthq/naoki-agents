package process

import (
	"naokiagents/service/core/application/interfaces"
	evalhelpers "naokiagents/service/core/application/usecases/tickets/evaluation/process/helpers"
)

// TicketEvaluation is the structured per-ticket output of the agent loop.
type TicketEvaluation = evalhelpers.TicketEvaluation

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
