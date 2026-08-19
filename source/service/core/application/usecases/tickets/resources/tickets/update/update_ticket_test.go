package update_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	updateticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/update"
	"naokiagents/service/core/domain/agent"
	"naokiagents/service/core/domain/job"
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
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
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

	uc := updateticket.NewUseCase(trackers, tickets, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, nil, passthroughTxMgr(), nil)
	name := "New name"
	resp, err := uc.Execute(context.Background(), updateticket.Command{
		TicketID: "ticket-1",
		Name:     &name,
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
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return nil, nil
		},
	}

	uc := updateticket.NewUseCase(trackers, tickets, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, nil, passthroughTxMgr(), nil)
	_, err := uc.Execute(context.Background(), updateticket.Command{
		TicketID: "nonexistent",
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
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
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

	uc := updateticket.NewUseCase(trackers, tickets, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, nil, passthroughTxMgr(), nil)
	resp, err := uc.Execute(context.Background(), updateticket.Command{
		TicketID: "ticket-1",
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
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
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

	uc := updateticket.NewUseCase(trackers, tickets, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, nil, passthroughTxMgr(), nil)
	name := "New name"
	_, err := uc.Execute(context.Background(), updateticket.Command{
		TicketID: "ticket-1",
		Name:     &name,
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// A session-origin (INTERACTIVE) ticket can also be made agentic: assigning an
// agent is allowed. Kind is only the creation origin, not a capability gate.
func TestExecute_AssignAgentInteractiveAllowed(t *testing.T) {
	agentID := "00000000-0000-4000-8000-00000000000a"
	assignmentCalled := false
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID: id, TicketTrackerID: "tracker-1", Kind: ticket.KindInteractive,
				Status: ticket.StatusInProgress, Priority: 1,
			}, nil
		},
		UpdateFn: func(_ context.Context, _ ticket.Ticket) error { return nil },
	}
	orgAgents := &testutil.MockOrgAgentRepository{
		GetByIDFn: func(_ context.Context, id string) (*organization.Agent, error) {
			return &organization.Agent{ID: id, Status: organization.AgentStatusActive}, nil
		},
	}
	ticketAgents := &testutil.MockTicketAgentRepository{
		SetAssignmentFn: func(_ context.Context, _ string, _ *string) error {
			assignmentCalled = true
			return nil
		},
	}

	uc := updateticket.NewUseCase(trackers, tickets, ticketAgents, orgAgents, nil, passthroughTxMgr(), nil)
	resp, err := uc.Execute(context.Background(), updateticket.Command{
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

func TestExecute_AssignAgent(t *testing.T) {
	agentID := "00000000-0000-4000-8000-00000000000a"
	assignmentCalled := false
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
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
		GetByIDFn: func(_ context.Context, id string) (*organization.Agent, error) {
			return &organization.Agent{ID: id, Status: organization.AgentStatusActive}, nil
		},
	}
	ticketAgents := &testutil.MockTicketAgentRepository{
		SetAssignmentFn: func(_ context.Context, ticketID string, aid *string) error {
			assignmentCalled = true
			if ticketID != "ticket-1" || aid == nil || *aid != agentID {
				t.Fatalf("assignment ticket=%q agent=%v", ticketID, aid)
			}
			return nil
		},
	}

	uc := updateticket.NewUseCase(trackers, tickets, ticketAgents, orgAgents, nil, passthroughTxMgr(), nil)
	resp, err := uc.Execute(context.Background(), updateticket.Command{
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

func TestExecute_MapsCanonicalFullstackAgentID(t *testing.T) {
	orgAgentID := "org-fullstack-1"
	canonical := agent.FullstackAgentID
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, TicketTrackerID: "tracker-1", Status: ticket.StatusBacklog, Priority: 1}, nil
		},
		UpdateFn: func(_ context.Context, tk ticket.Ticket) error {
			if tk.AssignedAgentID == nil || *tk.AssignedAgentID != orgAgentID {
				t.Fatalf("assigned agent = %v", tk.AssignedAgentID)
			}
			return nil
		},
	}
	orgAgents := &testutil.MockOrgAgentRepository{
		ListByOrganizationFn: func(context.Context) ([]organization.Agent, error) {
			return []organization.Agent{{
				ID: orgAgentID, Name: agent.FullstackAgentName, Status: organization.AgentStatusActive,
			}}, nil
		},
		GetByIDFn: func(_ context.Context, id string) (*organization.Agent, error) {
			if id != orgAgentID {
				t.Fatalf("GetByID id = %q, want %q", id, orgAgentID)
			}
			return &organization.Agent{ID: id, Status: organization.AgentStatusActive}, nil
		},
	}
	ticketAgents := &testutil.MockTicketAgentRepository{
		SetAssignmentFn: func(_ context.Context, _ string, aid *string) error {
			if aid == nil || *aid != orgAgentID {
				t.Fatalf("assignment agent = %v", aid)
			}
			return nil
		},
	}

	uc := updateticket.NewUseCase(trackers, tickets, ticketAgents, orgAgents, nil, passthroughTxMgr(), nil)
	resp, err := uc.Execute(context.Background(), updateticket.Command{
		TicketID:        "ticket-1",
		AssignedAgentID: &canonical,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.AssignedAgentID == nil || *resp.AssignedAgentID != orgAgentID {
		t.Fatalf("resp agent = %v", resp.AssignedAgentID)
	}
}

func TestExecute_AssignInactiveAgent(t *testing.T) {
	agentID := "00000000-0000-4000-8000-00000000000a"
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, TicketTrackerID: "tracker-1", Priority: 1}, nil
		},
	}
	orgAgents := &testutil.MockOrgAgentRepository{
		GetByIDFn: func(_ context.Context, _ string) (*organization.Agent, error) {
			return &organization.Agent{Status: organization.AgentStatusDisabled}, nil
		},
	}

	uc := updateticket.NewUseCase(trackers, tickets, &testutil.MockTicketAgentRepository{}, orgAgents, nil, passthroughTxMgr(), nil)
	_, err := uc.Execute(context.Background(), updateticket.Command{
		TicketID:        "ticket-1",
		AssignedAgentID: &agentID,
	})
	if !errors.Is(err, organization.ErrAgentNotActive) {
		t.Fatalf("expected ErrAgentNotActive, got %v", err)
	}
}

func TestExecute_ClearAgentCancelsInFlightJobs(t *testing.T) {
	existing := "00000000-0000-4000-8000-00000000000a"
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, TicketTrackerID: "tracker-1", AssignedAgentID: &existing}, nil
		},
		UpdateFn: func(_ context.Context, _ ticket.Ticket) error { return nil },
	}
	var cancelled []string
	jobs := &testutil.MockJobQueue{
		ListByTicketIDFn: func(_ context.Context, _ string) ([]job.Job, error) {
			return []job.Job{
				{ID: "job-running", Status: job.StatusRunning},
				{ID: "job-done", Status: job.StatusFinished},
			}, nil
		},
		CancelFn: func(_ context.Context, jobID string) error {
			cancelled = append(cancelled, jobID)
			return nil
		},
	}

	empty := ""
	uc := updateticket.NewUseCase(trackers, tickets, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, nil, passthroughTxMgr(), jobs)
	_, err := uc.Execute(context.Background(), updateticket.Command{
		TicketID:        "ticket-1",
		AssignedAgentID: &empty,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(cancelled) != 1 || cancelled[0] != "job-running" {
		t.Fatalf("cancelled = %v, want [job-running]", cancelled)
	}
}
