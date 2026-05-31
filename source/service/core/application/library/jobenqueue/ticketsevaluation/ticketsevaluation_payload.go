package ticketsevaluation

type JobPayload struct {
	Tickets    []string `json:"tickets"`
	SummaryRef *string  `json:"summary_ref,omitempty"`
}
