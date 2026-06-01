package library

import (
	"encoding/json"
	"testing"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
)

func TestEvaluationSummary(t *testing.T) {
	payload, _ := json.Marshal(ticket.Evaluation{Summary: "  hello  "})
	ev := &ticketevent.Event{
		Kind:     ticketevent.KindEvaluated,
		TicketID: "t-1",
		Payload:  payload,
	}
	if got := EvaluationSummary("t-1", ev); got != "hello" {
		t.Fatalf("got %q", got)
	}
	if EvaluationSummary("t-2", ev) != "" {
		t.Fatal("wrong ticket")
	}
}
