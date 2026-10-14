package get_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/testutil"
	getticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/get"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
)

func TestExecute_HappyPath(t *testing.T) {
	now := time.Now()

	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:              id,
				TicketTrackerID: "tracker-1",
				Name:            "Fix login bug",
				Description:     "Login fails on mobile",
				Status:          ticket.StatusBacklog,
				Priority:        2,
				Origin:          &ticket.Origin{ThreadID: "thread-1", Position: 8},
				CreatedAt:       now,
				UpdatedAt:       now,
			}, nil
		},
	}

	uc := getticket.NewUseCase(trackers, tickets, &testutil.MockTicketMemberRepository{})
	resp, err := uc.Execute(context.Background(), getticket.Command{
		TicketID: "ticket-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "ticket-1" {
		t.Errorf("ID = %q, want %q", resp.ID, "ticket-1")
	}
	if resp.Name != "Fix login bug" {
		t.Errorf("Name = %q, want %q", resp.Name, "Fix login bug")
	}
	if resp.Description != "Login fails on mobile" {
		t.Errorf("Description = %q, want %q", resp.Description, "Login fails on mobile")
	}
	if resp.Status != "BACKLOG" {
		t.Errorf("Status = %q, want %q", resp.Status, "BACKLOG")
	}
	if resp.Priority != 2 {
		t.Errorf("Priority = %d, want %d", resp.Priority, 2)
	}
	if resp.Origin == nil || resp.Origin.ThreadID != "thread-1" || resp.Origin.Position != 8 {
		t.Errorf("Origin = %+v", resp.Origin)
	}
}

func TestExecute_TicketNotFound(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return nil, nil
		},
	}

	uc := getticket.NewUseCase(trackers, tickets, &testutil.MockTicketMemberRepository{})
	_, err := uc.Execute(context.Background(), getticket.Command{
		TicketID: "nonexistent",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_GetError(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return nil, errors.New("db connection failed")
		},
	}

	uc := getticket.NewUseCase(trackers, tickets, &testutil.MockTicketMemberRepository{})
	_, err := uc.Execute(context.Background(), getticket.Command{
		TicketID: "ticket-1",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
