package ticketsexecution

type JobPayload struct {
	TicketID      string  `json:"ticket_id"`
	EvaluationRef *string `json:"evaluation_ref,omitempty"`
}
