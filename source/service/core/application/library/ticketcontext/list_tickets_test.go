package ticketcontext_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/library/ticketcontext"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/ports/output"
)

func TestListTickets_DefaultExcludesTerminalStatuses(t *testing.T) {
	var gotStatuses []ticket.Status
	tickets := &testutil.MockTicketRepository{
		ListByProjectAndStatusesFn: func(_ context.Context, _ string, statuses []ticket.Status) ([]ticket.Ticket, error) {
			gotStatuses = append([]ticket.Status(nil), statuses...)
			return []ticket.Ticket{{ID: "t-1", Name: "active"}}, nil
		},
	}
	scope := ticketcontext.JobScope{OrganizationID: "org-1", ProjectID: "proj-1", PrimaryTicketID: "t-1"}
	rows, err := ticketcontext.ListTickets(context.Background(), ticketcontext.Repos{
		Tickets: tickets,
		Log:     output.Discard,
	}, scope, ticketcontext.ListTicketsInput{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %d", len(rows))
	}
	want := ticketcontext.DefaultActiveListStatuses()
	if len(gotStatuses) != len(want) {
		t.Fatalf("statuses = %v, want %v", gotStatuses, want)
	}
	for i := range want {
		if gotStatuses[i] != want[i] {
			t.Fatalf("statuses[%d] = %s want %s", i, gotStatuses[i], want[i])
		}
	}
	for _, excluded := range []ticket.Status{ticket.StatusDone, ticket.StatusDelivered, ticket.StatusCancelled} {
		for _, s := range gotStatuses {
			if s == excluded {
				t.Fatalf("default list includes terminal %s", excluded)
			}
		}
	}
}

func TestListTickets_ExplicitStatusPassthrough(t *testing.T) {
	var gotStatuses []ticket.Status
	tickets := &testutil.MockTicketRepository{
		ListByProjectAndStatusesFn: func(_ context.Context, _ string, statuses []ticket.Status) ([]ticket.Ticket, error) {
			gotStatuses = statuses
			return nil, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(context.Context, string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{OrganizationID: "org-1", ProjectID: "proj-1"}, nil
		},
	}
	scope := ticketcontext.JobScope{OrganizationID: "org-1", ProjectID: "proj-1", PrimaryTicketID: "t-1"}
	_, err := ticketcontext.ListTickets(context.Background(), ticketcontext.Repos{
		Tickets:  tickets,
		Trackers: trackers,
		Log:      output.Discard,
	}, scope, ticketcontext.ListTicketsInput{Status: []ticket.Status{ticket.StatusDone}})
	if err != nil {
		t.Fatal(err)
	}
	if len(gotStatuses) != 1 || gotStatuses[0] != ticket.StatusDone {
		t.Fatalf("statuses = %v", gotStatuses)
	}
}
