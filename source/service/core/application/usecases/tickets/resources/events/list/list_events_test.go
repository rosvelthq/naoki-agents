package list_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	listevents "naokiagents/service/core/application/usecases/tickets/resources/events/list"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/domain/tickettracker"
)

type fakeEvents struct {
	testutil.TicketEventGetByIDNoop
	rows []ticketevent.Event
	err  error
}

func (f *fakeEvents) Append(_ context.Context, e ticketevent.Event) (string, error) {
	f.rows = append(f.rows, e)
	return e.ID, nil
}

func (f *fakeEvents) LastByKind(context.Context, string, ticketevent.Kind) (*ticketevent.Event, error) {
	return nil, nil
}

func (f *fakeEvents) CountByKindSince(context.Context, string, ticketevent.Kind, time.Time) (int, error) {
	return 0, nil
}

func (f *fakeEvents) ListByTicket(_ context.Context, ticketID string, _, _ int) ([]ticketevent.Event, int, error) {
	if f.err != nil {
		return nil, 0, f.err
	}
	var out []ticketevent.Event
	for _, ev := range f.rows {
		if ev.TicketID == ticketID {
			out = append(out, ev)
		}
	}
	return out, len(out), nil
}

func TestExecute_HappyPath(t *testing.T) {
	created := time.Date(2026, 6, 11, 12, 0, 0, 0, time.UTC)
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "t-1", TicketTrackerID: "tracker-1"}, nil
		},
	}
	events := &fakeEvents{
		rows: []ticketevent.Event{
			{
				ID:        "ev-1",
				TicketID:  "t-1",
				Kind:      ticketevent.KindEvaluated,
				Status:    ticketevent.StatusSucceeded,
				Payload:   json.RawMessage(`{"verdict":"MEDIUM_OR_LOWER"}`),
				CreatedAt: created,
			},
		},
	}

	uc := listevents.NewUseCase(trackers, tickets, events)
	resp, err := uc.Execute(context.Background(), listevents.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Items) != 1 {
		t.Fatalf("len(Items) = %d, want 1", len(resp.Items))
	}
	if resp.Items[0].ID != "ev-1" || resp.Items[0].Kind != "EVALUATED" {
		t.Fatalf("item = %+v", resp.Items[0])
	}
	if resp.Total != 1 {
		t.Errorf("Total = %d, want 1", resp.Total)
	}
}

func TestExecute_WrongOrganization(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{OrganizationID: "org-other"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "t-1", TicketTrackerID: "tracker-1"}, nil
		},
	}

	uc := listevents.NewUseCase(trackers, tickets, &fakeEvents{})
	_, err := uc.Execute(context.Background(), listevents.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "ticket not found") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestExecute_RepoError(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "t-1", TicketTrackerID: "tracker-1"}, nil
		},
	}
	events := &fakeEvents{err: errors.New("db error")}

	uc := listevents.NewUseCase(trackers, tickets, events)
	_, err := uc.Execute(context.Background(), listevents.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
