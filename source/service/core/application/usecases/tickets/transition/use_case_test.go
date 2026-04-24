package transition_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	transitionticket "naokiagents/service/core/application/usecases/tickets/transition"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
)

func TestExecute_HappyPath(t *testing.T) {
	current := &ticket.Ticket{
		ID:              "t-1",
		TicketTrackerID: "tracker-1",
		Name:            "Task",
		Status:          ticket.StatusBacklog,
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", OrganizationID: "org-1"}, nil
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

	uc := transitionticket.NewUseCase(trackers, tickets, nil, nil)
	resp, err := uc.Execute(context.Background(), transitionticket.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
		Status:         "TODO",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != "TODO" {
		t.Errorf("Status = %q, want %q", resp.Status, "TODO")
	}
	if current.Status != ticket.StatusTodo {
		t.Errorf("persisted Status = %q, want %q", current.Status, ticket.StatusTodo)
	}
}

func TestExecute_TransitionToBlocked(t *testing.T) {
	listBlockersCalled := false
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:              "t-1",
				TicketTrackerID: "tracker-1",
				Status:          ticket.StatusDoing,
			}, nil
		},
		UpdateFn: func(_ context.Context, _ ticket.Ticket) error { return nil },
		ListBlockersFn: func(_ context.Context, ticketID string) ([]ticket.Relation, error) {
			listBlockersCalled = true
			return []ticket.Relation{
				{ID: "r-1", FromTicketID: ticketID, ToTicketID: "blocker-1", Type: ticket.RelationBlockedBy},
				{ID: "r-2", FromTicketID: ticketID, ToTicketID: "blocker-2", Type: ticket.RelationBlockedBy},
			}, nil
		},
	}

	uc := transitionticket.NewUseCase(trackers, tickets, nil, nil)
	resp, err := uc.Execute(context.Background(), transitionticket.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
		Status:         "BLOCKED",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !listBlockersCalled {
		t.Error("expected ListBlockers to be called")
	}
	if len(resp.BlockedEvents) != 2 {
		t.Fatalf("BlockedEvents len = %d, want 2", len(resp.BlockedEvents))
	}
	if resp.BlockedEvents[0].BlockerID != "blocker-1" || resp.BlockedEvents[1].BlockerID != "blocker-2" {
		t.Errorf("BlockerIDs = [%q, %q], want [blocker-1, blocker-2]",
			resp.BlockedEvents[0].BlockerID, resp.BlockedEvents[1].BlockerID)
	}
	if len(resp.UnblockedEvents) != 0 {
		t.Errorf("UnblockedEvents len = %d, want 0", len(resp.UnblockedEvents))
	}
}

func TestExecute_TransitionFromBlocked(t *testing.T) {
	listBlockersCalled := false
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:              "t-1",
				TicketTrackerID: "tracker-1",
				Status:          ticket.StatusBlocked,
			}, nil
		},
		UpdateFn: func(_ context.Context, _ ticket.Ticket) error { return nil },
		ListBlockersFn: func(_ context.Context, ticketID string) ([]ticket.Relation, error) {
			listBlockersCalled = true
			return []ticket.Relation{
				{ID: "r-1", FromTicketID: ticketID, ToTicketID: "blocker-1", Type: ticket.RelationBlockedBy},
			}, nil
		},
	}

	uc := transitionticket.NewUseCase(trackers, tickets, nil, nil)
	resp, err := uc.Execute(context.Background(), transitionticket.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
		Status:         "TODO",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !listBlockersCalled {
		t.Error("expected ListBlockers to be called")
	}
	if len(resp.UnblockedEvents) != 1 {
		t.Fatalf("UnblockedEvents len = %d, want 1", len(resp.UnblockedEvents))
	}
	if resp.UnblockedEvents[0].ResolvedBlockerID != "blocker-1" {
		t.Errorf("ResolvedBlockerID = %q, want %q", resp.UnblockedEvents[0].ResolvedBlockerID, "blocker-1")
	}
	if len(resp.BlockedEvents) != 0 {
		t.Errorf("BlockedEvents len = %d, want 0", len(resp.BlockedEvents))
	}
}

func TestExecute_NoBlockingEvents(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:              "t-1",
				TicketTrackerID: "tracker-1",
				Status:          ticket.StatusTodo,
			}, nil
		},
		UpdateFn: func(_ context.Context, _ ticket.Ticket) error { return nil },
	}

	uc := transitionticket.NewUseCase(trackers, tickets, nil, nil)
	resp, err := uc.Execute(context.Background(), transitionticket.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
		Status:         "DOING",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.BlockedEvents) != 0 {
		t.Errorf("BlockedEvents len = %d, want 0", len(resp.BlockedEvents))
	}
	if len(resp.UnblockedEvents) != 0 {
		t.Errorf("UnblockedEvents len = %d, want 0", len(resp.UnblockedEvents))
	}
}

func TestExecute_InvalidTransition(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:              "t-1",
				TicketTrackerID: "tracker-1",
				Status:          ticket.StatusDone,
			}, nil
		},
	}

	uc := transitionticket.NewUseCase(trackers, tickets, nil, nil)
	_, err := uc.Execute(context.Background(), transitionticket.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
		Status:         "DOING",
	})
	if err == nil {
		t.Fatal("expected error for invalid transition, got nil")
	}
}

func TestExecute_TicketNotFound(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return nil, nil
		},
	}

	uc := transitionticket.NewUseCase(trackers, tickets, nil, nil)
	_, err := uc.Execute(context.Background(), transitionticket.Command{
		OrganizationID: "org-1",
		TicketID:       "t-1",
		Status:         "TODO",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
