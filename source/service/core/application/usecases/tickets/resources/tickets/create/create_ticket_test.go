package create_test

import (
	"context"
	"errors"
	"testing"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/usecases/testutil"
	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
)

func TestExecute_HappyPath(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		CreateFn: func(_ context.Context, tk ticket.Ticket) (string, error) {
			if tk.Name != "Fix login bug" {
				t.Errorf("Name = %q, want %q", tk.Name, "Fix login bug")
			}
			return "ticket-1", nil
		},
	}

	uc := createticket.NewUseCase(trackers, tickets, &testutil.MockTicketAgentRepository{}, broadcastutil.NoopBroadcast, nil, nil)
	resp, err := uc.Execute(context.Background(), createticket.Command{
		AccountID:   "a-1",
		TrackerID:   "tracker-1",
		Name:        "Fix login bug",
		Description: "Login fails on mobile",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "ticket-1" {
		t.Errorf("ID = %q, want %q", resp.ID, "ticket-1")
	}
	if resp.Status != "BACKLOG" {
		t.Errorf("Status = %q, want %q", resp.Status, "BACKLOG")
	}
}

func TestExecute_AssignsAgent(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		CreateFn: func(_ context.Context, _ ticket.Ticket) (string, error) {
			return "ticket-1", nil
		},
	}
	var gotTicket string
	var gotAgent *string
	ticketAgents := &testutil.MockTicketAgentRepository{
		SetAssignmentFn: func(_ context.Context, ticketID string, agentID *string) error {
			gotTicket, gotAgent = ticketID, agentID
			return nil
		},
	}

	agentID := "agent-9"
	uc := createticket.NewUseCase(trackers, tickets, ticketAgents, broadcastutil.NoopBroadcast, nil, nil)
	_, err := uc.Execute(context.Background(), createticket.Command{
		AccountID:       "a-1",
		TrackerID:       "tracker-1",
		Name:            "Build app",
		Description:     "Everything",
		AssignedAgentID: &agentID,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotTicket != "ticket-1" || gotAgent == nil || *gotAgent != "agent-9" {
		t.Errorf("SetAssignment(ticket=%q, agent=%v), want (ticket-1, agent-9)", gotTicket, gotAgent)
	}
}

func TestExecute_InteractiveCreatesSession(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id}, nil
		},
	}
	var createdKind ticket.Kind
	var threadTypes []ticket.ThreadType
	tickets := &testutil.MockTicketRepository{
		CreateFn: func(_ context.Context, tk ticket.Ticket) (string, error) {
			createdKind = tk.Kind
			return "ticket-1", nil
		},
		CreateThreadFn: func(_ context.Context, th ticket.Thread) (string, error) {
			threadTypes = append(threadTypes, th.Type)
			return "thread-" + string(th.Type), nil
		},
	}
	var memberAdded bool
	members := &testutil.MockTicketMemberRepository{
		AddFn: func(_ context.Context, _, _ string) error { memberAdded = true; return nil },
	}
	var ensured bool
	sessions := &testutil.MockSessionStateRepository{
		EnsureFn: func(_ context.Context, _, _, _ string) error { ensured = true; return nil },
	}

	kind := string(ticket.KindInteractive)
	uc := createticket.NewUseCase(trackers, tickets, &testutil.MockTicketAgentRepository{}, broadcastutil.NoopBroadcast, members, sessions)
	resp, err := uc.Execute(context.Background(), createticket.Command{
		AccountID:   "a-1",
		TrackerID:   "tracker-1",
		Name:        "Build app",
		Description: "Everything",
		Kind:        &kind,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if createdKind != ticket.KindInteractive {
		t.Errorf("created kind = %q, want INTERACTIVE", createdKind)
	}
	if resp.Status != string(ticket.StatusInProgress) {
		t.Errorf("Status = %q, want IN_PROGRESS", resp.Status)
	}
	if resp.ChatThreadID == "" || resp.WorklogThreadID == "" {
		t.Errorf("expected chat+worklog thread ids, got chat=%q worklog=%q", resp.ChatThreadID, resp.WorklogThreadID)
	}
	if len(threadTypes) != 2 || !memberAdded || !ensured {
		t.Errorf("interactive setup incomplete: threads=%v member=%v ensured=%v", threadTypes, memberAdded, ensured)
	}
}

func TestExecute_InteractiveWithoutDepsFails(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id}, nil
		},
	}
	kind := string(ticket.KindInteractive)
	uc := createticket.NewUseCase(trackers, &testutil.MockTicketRepository{}, &testutil.MockTicketAgentRepository{}, broadcastutil.NoopBroadcast, nil, nil)
	_, err := uc.Execute(context.Background(), createticket.Command{
		AccountID: "a-1", TrackerID: "tracker-1", Name: "X", Description: "Y", Kind: &kind,
	})
	if err == nil {
		t.Fatal("expected error when session deps are not wired, got nil")
	}
}

func TestExecute_TrackerNotFound(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return nil, nil
		},
	}

	uc := createticket.NewUseCase(trackers, &testutil.MockTicketRepository{}, &testutil.MockTicketAgentRepository{}, broadcastutil.NoopBroadcast, nil, nil)
	_, err := uc.Execute(context.Background(), createticket.Command{
		AccountID:   "a-1",
		TrackerID:   "nope",
		Name:        "Test",
		Description: "Desc",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_ValidationFails(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id}, nil
		},
	}

	uc := createticket.NewUseCase(trackers, &testutil.MockTicketRepository{}, &testutil.MockTicketAgentRepository{}, broadcastutil.NoopBroadcast, nil, nil)
	_, err := uc.Execute(context.Background(), createticket.Command{
		AccountID:   "a-1",
		TrackerID:   "tracker-1",
		Name:        "",
		Description: "Missing name",
	})
	if err == nil {
		t.Fatal("expected error for empty name, got nil")
	}
}

func TestExecute_CreateFails(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		CreateFn: func(_ context.Context, _ ticket.Ticket) (string, error) {
			return "", errors.New("insert failed")
		},
	}

	uc := createticket.NewUseCase(trackers, tickets, &testutil.MockTicketAgentRepository{}, broadcastutil.NoopBroadcast, nil, nil)
	_, err := uc.Execute(context.Background(), createticket.Command{
		AccountID:   "a-1",
		TrackerID:   "tracker-1",
		Name:        "Test",
		Description: "Desc",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
