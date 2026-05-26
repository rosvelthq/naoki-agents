package helpers

import (
	"testing"

	"naokiagents/service/core/domain/broadcastenvelope"
)

func TestTicketExecuted_BroadcastShape(t *testing.T) {
	m := TicketExecuted{Tracker: "trk", Ticket: "t1", Job: "j1"}
	if got := m.Channels()[0]; got != "tracker:trk" {
		t.Errorf("channels[0] = %q", got)
	}
	if m.Kind() != broadcastenvelope.KindTicketExecuted {
		t.Errorf("Kind = %q", m.Kind())
	}
}
