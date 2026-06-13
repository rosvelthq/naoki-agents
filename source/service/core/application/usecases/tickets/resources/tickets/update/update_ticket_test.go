package update_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	updateticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/update"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
)

func passthroughTxMgr() *testutil.MockTxManager {
	return &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
			return ctx, &testutil.MockTx{
				CommitFn:   func() error { return nil },
				RollbackFn: func() error { return nil },
			}, nil
		},
	}
}

func TestExecute_HappyPath(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:              id,
				TicketTrackerID: "tracker-1",
				Name:            "Old name",
				Description:     "Old desc",
				Status:          ticket.StatusBacklog,
				Priority:        1,
			}, nil
		},
		UpdateFn: func(_ context.Context, tk ticket.Ticket) error {
			if tk.Name != "New name" {
				t.Errorf("Name = %q, want %q", tk.Name, "New name")
			}
			return nil
		},
	}

	uc := updateticket.NewUseCase(trackers, tickets, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, nil, passthroughTxMgr())
	name := "New name"
	resp, err := uc.Execute(context.Background(), updateticket.Command{
		OrganizationID: "org-1",
		TicketID:       "ticket-1",
		Name:           &name,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Name != "New name" {
		t.Errorf("Name = %q, want %q", resp.Name, "New name")
	}
	if resp.ID != "ticket-1" {
		t.Errorf("ID = %q, want %q", resp.ID, "ticket-1")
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

	uc := updateticket.NewUseCase(trackers, tickets, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, nil, passthroughTxMgr())
	_, err := uc.Execute(context.Background(), updateticket.Command{
		OrganizationID: "org-1",
		TicketID:       "nonexistent",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, ticket.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestExecute_NoChanges(t *testing.T) {
	updateCalled := false
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:              id,
				TicketTrackerID: "tracker-1",
				Name:            "Same name",
				Description:     "Same desc",
				Status:          ticket.StatusBacklog,
				Priority:        1,
			}, nil
		},
		UpdateFn: func(_ context.Context, _ ticket.Ticket) error {
			updateCalled = true
			return nil
		},
	}

	uc := updateticket.NewUseCase(trackers, tickets, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, nil, passthroughTxMgr())
	resp, err := uc.Execute(context.Background(), updateticket.Command{
		OrganizationID: "org-1",
		TicketID:       "ticket-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if updateCalled {
		t.Error("Update should not be called when no fields change")
	}
	if resp.Name != "Same name" {
		t.Errorf("Name = %q, want %q", resp.Name, "Same name")
	}
}

func TestExecute_UpdateFails(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:              id,
				TicketTrackerID: "tracker-1",
				Name:            "Old name",
				Status:          ticket.StatusBacklog,
				Priority:        1,
			}, nil
		},
		UpdateFn: func(_ context.Context, _ ticket.Ticket) error {
			return errors.New("update failed")
		},
	}

	uc := updateticket.NewUseCase(trackers, tickets, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, nil, passthroughTxMgr())
	name := "New name"
	_, err := uc.Execute(context.Background(), updateticket.Command{
		OrganizationID: "org-1",
		TicketID:       "ticket-1",
		Name:           &name,
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_AssignAgent(t *testing.T) {
	agentID := "00000000-0000-4000-8000-00000000000a"
	assignmentCalled := false
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID: id, TicketTrackerID: "tracker-1", Status: ticket.StatusBacklog, Priority: 1,
			}, nil
		},
		UpdateFn: func(_ context.Context, tk ticket.Ticket) error {
			if tk.AssignedAgentID == nil || *tk.AssignedAgentID != agentID {
				t.Fatalf("assigned agent = %v", tk.AssignedAgentID)
			}
			return nil
		},
	}
	orgAgents := &testutil.MockOrgAgentRepository{
		GetByIDFn: func(_ context.Context, _, id string) (*organization.Agent, error) {
			return &organization.Agent{ID: id, Status: organization.AgentStatusActive}, nil
		},
	}
	ticketAgents := &testutil.MockTicketAgentRepository{
		SetAssignmentFn: func(_ context.Context, orgID, ticketID string, aid *string) error {
			assignmentCalled = true
			if orgID != "org-1" || ticketID != "ticket-1" || aid == nil || *aid != agentID {
				t.Fatalf("assignment org=%q ticket=%q agent=%v", orgID, ticketID, aid)
			}
			return nil
		},
	}

	uc := updateticket.NewUseCase(trackers, tickets, ticketAgents, orgAgents, nil, passthroughTxMgr())
	resp, err := uc.Execute(context.Background(), updateticket.Command{
		OrganizationID:  "org-1",
		TicketID:        "ticket-1",
		AssignedAgentID: &agentID,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !assignmentCalled {
		t.Fatal("SetAssignment was not called")
	}
	if resp.AssignedAgentID == nil || *resp.AssignedAgentID != agentID {
		t.Fatalf("resp agent = %v", resp.AssignedAgentID)
	}
}

func TestExecute_AssignInactiveAgent(t *testing.T) {
	agentID := "00000000-0000-4000-8000-00000000000a"
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, TicketTrackerID: "tracker-1", Priority: 1}, nil
		},
	}
	orgAgents := &testutil.MockOrgAgentRepository{
		GetByIDFn: func(_ context.Context, _, _ string) (*organization.Agent, error) {
			return &organization.Agent{Status: organization.AgentStatusDisabled}, nil
		},
	}

	uc := updateticket.NewUseCase(trackers, tickets, &testutil.MockTicketAgentRepository{}, orgAgents, nil, passthroughTxMgr())
	_, err := uc.Execute(context.Background(), updateticket.Command{
		OrganizationID:  "org-1",
		TicketID:        "ticket-1",
		AssignedAgentID: &agentID,
	})
	if !errors.Is(err, organization.ErrAgentNotActive) {
		t.Fatalf("expected ErrAgentNotActive, got %v", err)
	}
}
