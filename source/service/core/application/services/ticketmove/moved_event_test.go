package ticketmove_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/interfaces"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	movedpayload "naokiagents/service/core/application/library/ticketeventappend/moved"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/tickettracker"
)

type recordedEvents struct {
	got []interfaces.TicketEventAppendRequest
}

func (r *recordedEvents) Append(_ context.Context, reqs ...interfaces.TicketEventAppendRequest) ([]string, error) {
	r.got = append(r.got, reqs...)
	return make([]string, len(reqs)), nil
}

// A status change shows in the ticket's Activity, which promises "Status
// changes and events" and stayed empty for every manual move.
func TestMove_RecordsStatusChangeInActivity(t *testing.T) {
	current := &ticket.Ticket{ID: "t-1", TicketTrackerID: "tracker-1", Status: ticket.StatusBacklog, Substatus: string(ticket.StatusBacklog)}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			cp := *current
			return &cp, nil
		},
		UpdateFn: func(_ context.Context, tk ticket.Ticket) error {
			current = &tk
			return nil
		},
	}
	events := &recordedEvents{}
	sm := ticketmove.WithEventLog(ticketmove.NewTicketMoveService(trackers, tickets, nil, nil, nil, nil, broadcastutil.NoopBroadcast), events)

	if _, err := moveStatus(sm, "org-1", "t-1", ticket.StatusToDo); err != nil {
		t.Fatalf("move: %v", err)
	}
	if len(events.got) != 1 {
		t.Fatalf("recorded %d events, want 1", len(events.got))
	}
	ev := events.got[0]
	if ev.Kind() != ticketevent.KindMoved || ev.RequestTicketID() != "t-1" {
		t.Errorf("event = %s on %s", ev.Kind(), ev.RequestTicketID())
	}
	raw, err := ev.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	p, err := movedpayload.DecodePayload(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.DisplayMsg != "Backlog → To Do" {
		t.Errorf("display_message = %q", p.DisplayMsg)
	}

	// Moving to where it already is changes nothing worth recording.
	events.got = nil
	if _, err := moveStatus(sm, "org-1", "t-1", ticket.StatusToDo); err != nil {
		t.Fatalf("second move: %v", err)
	}
	if len(events.got) != 0 {
		t.Errorf("recorded %d events for a move that changed no status", len(events.got))
	}
}
