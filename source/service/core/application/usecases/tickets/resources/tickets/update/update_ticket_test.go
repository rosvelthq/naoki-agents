package update_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"naokiagents/service/core/application/library/jobenqueue/ticketsevaluation"
	"naokiagents/service/core/application/library/jobenqueue/ticketsexecution"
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
	// The queue matches by key, as the real ones do. The execution job gets
	// its keys from the request that enqueues it, so this checks that what
	// the enqueuer declares is what the cancel looks up.
	execKeys := ticketsexecution.JobRequest{TicketID: "ticket-1"}.Keys()
	queued := []job.Job{
		{ID: "exec-open", Kind: job.KindExecution, Status: job.StatusRunning, Keys: execKeys},
		{ID: "exec-done", Kind: job.KindExecution, Status: job.StatusFinished, Keys: execKeys},
		{ID: "exec-other-ticket", Kind: job.KindExecution, Status: job.StatusRunning, Keys: ticketsexecution.JobRequest{TicketID: "ticket-2"}.Keys()},
		{ID: "eval-open", Kind: job.KindEvaluation, Status: job.StatusQueued, Keys: ticketsevaluation.JobRequest{Tickets: []string{"ticket-0", "ticket-1"}}.Keys()},
		// Carries the ticket key but is not the agent's work: it must survive.
		{ID: "teardown-open", Kind: job.KindEnvironmentTeardown, Status: job.StatusQueued, Keys: []string{job.TicketKey("ticket-1")}},
	}
	var cancelled []string
	jobs := &testutil.MockJobQueue{
		ListByKeysFn: func(_ context.Context, keys []string, activeOnly bool) ([]job.Job, error) {
			var out []job.Job
			for _, j := range queued {
				if activeOnly && j.Status.IsTerminal() {
					continue
				}
				for _, k := range j.Keys {
					if slices.Contains(keys, k) {
						out = append(out, j)
						break
					}
				}
			}
			return out, nil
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
	slices.Sort(cancelled)
	if want := []string{"eval-open", "exec-open"}; !slices.Equal(cancelled, want) {
		t.Fatalf("cancelled = %v, want %v (the open execution and evaluation of ticket-1, nothing else)", cancelled, want)
	}
}

// The due date set from the ticket's sidebar used to be dropped: the update
// had no field for it, so the date never reached the ticket row.
func TestExecute_DueDate(t *testing.T) {
	due := time.Date(2026, 10, 13, 0, 0, 0, 0, time.UTC)
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
		},
	}
	cases := []struct {
		name    string
		current *time.Time
		cmd     updateticket.Command
		want    *time.Time
		writes  bool
	}{
		{"set", nil, updateticket.Command{DueDate: &due}, &due, true},
		{"clear", &due, updateticket.Command{ClearDueDate: true}, nil, true},
		{"absent keeps it", &due, updateticket.Command{}, &due, false},
		{"same date is no write", &due, updateticket.Command{DueDate: &due}, &due, false},
	}
	for _, tc := range cases {
		var written *ticket.Ticket
		tickets := &testutil.MockTicketRepository{
			GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
				return &ticket.Ticket{ID: id, TicketTrackerID: "tracker-1", DueDate: tc.current}, nil
			},
			UpdateFn: func(_ context.Context, tk ticket.Ticket) error {
				written = &tk
				return nil
			},
		}
		uc := updateticket.NewUseCase(trackers, tickets, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, nil, passthroughTxMgr(), nil)
		tc.cmd.TicketID = "ticket-1"
		resp, err := uc.Execute(context.Background(), tc.cmd)
		if err != nil {
			t.Fatalf("%s: Execute: %v", tc.name, err)
		}
		if (written != nil) != tc.writes {
			t.Errorf("%s: wrote = %v, want %v", tc.name, written != nil, tc.writes)
		}
		if !sameTime(resp.DueDate, tc.want) {
			t.Errorf("%s: DueDate = %v, want %v", tc.name, resp.DueDate, tc.want)
		}
		if written != nil && !sameTime(written.DueDate, tc.want) {
			t.Errorf("%s: written DueDate = %v, want %v", tc.name, written.DueDate, tc.want)
		}
	}
}

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}
