package library

import "naokiagents/service/core/domain/ticket"

// TicketEvaluation is the structured per-ticket output of the evaluation agent loop.
// Verdict is derived in apply from (Complexity, Confidence).
type TicketEvaluation struct {
	TicketID   string
	Complexity ticket.ComplexityTier
	Confidence int
	Summary    string
	Reasoning  string
}
