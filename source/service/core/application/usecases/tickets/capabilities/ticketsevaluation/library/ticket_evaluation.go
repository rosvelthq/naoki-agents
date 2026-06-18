package library

import "naokiagents/service/core/domain/ticket"

// TicketEvaluation is the structured per-ticket output of the evaluation agent loop.
type TicketEvaluation struct {
	TicketID   string
	Effort     ticket.Effort
	Verdict    ticket.EvaluationVerdict
	Confidence int
	Summary    string
	Reasoning  string
}
