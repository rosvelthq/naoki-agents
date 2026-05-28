package helpers

import "naokiagents/service/core/domain/ticket"

// TicketEvaluation is the structured per-ticket output of the agent loop.
// The job runs ONE agent across all repositories of the project (the
// environments are per-repo; the reasoning is single) and emits one entry
// per ticket carried in the payload.
//
// Verdict is NOT produced by the LLM — it is derived from
// (Complexity, Confidence) by [ticket.DeriveVerdict] inside applyevaluation,
// so the branching rule lives in one place. We keep the raw axes here.
type TicketEvaluation struct {
	TicketID   string
	Complexity ticket.ComplexityTier
	Confidence int    // 0..100
	Summary    string // feeds downstream EXECUTION job (and the comment)
	Reasoning  string // optional trace; surfaced in the system thread
}
