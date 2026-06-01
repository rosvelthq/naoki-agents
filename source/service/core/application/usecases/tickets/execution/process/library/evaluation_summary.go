package library

import (
	"encoding/json"
	"strings"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
)

// EvaluationSummary returns the evaluation summary text when the event matches ticketID.
func EvaluationSummary(ticketID string, ev *ticketevent.Event) string {
	if ev == nil || strings.TrimSpace(ticketID) == "" {
		return ""
	}
	if ev.Kind != ticketevent.KindEvaluated || ev.TicketID != ticketID {
		return ""
	}
	var row ticket.Evaluation
	if err := json.Unmarshal(ev.Payload, &row); err != nil {
		return ""
	}
	return strings.TrimSpace(row.Summary)
}
