package helpers

import (
	"testing"

	"naokiagents/service/core/domain/broadcastenvelope"
)

func TestTicketEvaluated_BroadcastShape(t *testing.T) {
	m := TicketEvaluated{Tracker: "trk", Ticket: "t1", Job: "j1"}
	if got := m.Channels()[0]; got != "tracker:trk" {
		t.Errorf("channels[0] = %q", got)
	}
	if m.Kind() != broadcastenvelope.KindTicketEvaluated {
		t.Errorf("Kind = %q", m.Kind())
	}
}
