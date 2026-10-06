package create_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/usecases/testutil"
	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
	"naokiagents/service/core/domain/agent"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
)

func entitlementsOK() *testutil.MockEntitlementsService {
	return &testutil.MockEntitlementsService{}
}

func TestExecute_HappyPath(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		CreateFn: func(_ context.Context, tk ticket.Ticket) (string, error) {
			if tk.Name != "Fix login bug" {
				t.Errorf("Name = %q, want %q", tk.Name, "Fix login bug")
			}
			return "ticket-1", nil
		},
		ListThreadsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Thread, int, error) {
			return nil, 0, nil
		},
		CreateThreadFn: func(_ context.Context, th ticket.Thread) (string, error) {
			return "th-" + string(th.Type), nil
		},
	}

	uc := createticket.NewUseCase(trackers, tickets, &testutil.MockTicketMemberRepository{}, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, broadcastutil.NoopBroadcast, entitlementsOK())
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
	uc := createticket.NewUseCase(trackers, tickets, &testutil.MockTicketMemberRepository{}, ticketAgents, &testutil.MockOrgAgentRepository{}, broadcastutil.NoopBroadcast, entitlementsOK())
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

func TestExecute_MapsCanonicalFullstackAgentID(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, OrganizationID: "org-1"}, nil
		},
	}
	var assigned *string
	tickets := &testutil.MockTicketRepository{
		CreateFn: func(_ context.Context, tk ticket.Ticket) (string, error) {
			assigned = tk.AssignedAgentID
			return "ticket-1", nil
		},
	}
	orgAgents := &testutil.MockOrgAgentRepository{
		ListByOrganizationFn: func(context.Context) ([]organization.Agent, error) {
			return []organization.Agent{{
				ID: "org-fullstack-1", Name: agent.FullstackAgentName, Status: organization.AgentStatusActive,
			}}, nil
		},
	}
	canonical := agent.FullstackAgentID
	uc := createticket.NewUseCase(trackers, tickets, &testutil.MockTicketMemberRepository{}, &testutil.MockTicketAgentRepository{}, orgAgents, broadcastutil.NoopBroadcast, entitlementsOK())
	if _, err := uc.Execute(context.Background(), createticket.Command{
		AccountID: "a-1", TrackerID: "tracker-1", Name: "Calc", Description: "Build",
		AssignedAgentID: &canonical,
	}); err != nil {
		t.Fatal(err)
	}
	if assigned == nil || *assigned != "org-fullstack-1" {
		t.Fatalf("assigned = %v, want org-fullstack-1", assigned)
	}
}

func TestExecute_TrackerNotFound(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return nil, nil
		},
	}

	uc := createticket.NewUseCase(trackers, &testutil.MockTicketRepository{}, &testutil.MockTicketMemberRepository{}, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, broadcastutil.NoopBroadcast, entitlementsOK())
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
			return &tickettracker.TicketTracker{ID: id, OrganizationID: "org-1"}, nil
		},
	}

	uc := createticket.NewUseCase(trackers, &testutil.MockTicketRepository{}, &testutil.MockTicketMemberRepository{}, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, broadcastutil.NoopBroadcast, entitlementsOK())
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
			return &tickettracker.TicketTracker{ID: id, OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		CreateFn: func(_ context.Context, _ ticket.Ticket) (string, error) {
			return "", errors.New("insert failed")
		},
	}

	uc := createticket.NewUseCase(trackers, tickets, &testutil.MockTicketMemberRepository{}, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, broadcastutil.NoopBroadcast, entitlementsOK())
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

func TestNewUseCase_PanicsWithoutEntitlements(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	createticket.NewUseCase(nil, nil, nil, nil, nil, broadcastutil.NoopBroadcast, nil)
}

func TestExecute_ChecksTicketsBeforeWrite(t *testing.T) {
	var order []string
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		CreateFn: func(_ context.Context, _ ticket.Ticket) (string, error) {
			order = append(order, "write")
			return "ticket-1", nil
		},
	}
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error {
			order = append(order, "check")
			return nil
		},
	}
	uc := createticket.NewUseCase(trackers, tickets, &testutil.MockTicketMemberRepository{}, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, broadcastutil.NoopBroadcast, ent)
	if _, err := uc.Execute(context.Background(), createticket.Command{
		AccountID: "a-1", TrackerID: "tracker-1", Name: "Test", Description: "Desc",
	}); err != nil {
		t.Fatal(err)
	}
	if len(order) != 2 || order[0] != "check" || order[1] != "write" {
		t.Fatalf("order = %v, want [check write]", order)
	}
	if ent.LastCheck.OrganizationID != "org-1" || ent.LastCheck.Feature != billing.FeatureTickets || ent.LastCheck.Requested != 1 || ent.LastCheck.SubjectID != "" {
		t.Fatalf("check = %#v", ent.LastCheck)
	}
}

func TestExecute_LimitReachedSkipsWrite(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		CreateFn: func(_ context.Context, _ ticket.Ticket) (string, error) {
			t.Fatal("Create must not run when tickets are full")
			return "", nil
		},
	}
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error {
			return billing.LimitReached(billing.FeatureTickets, 50, 50)
		},
	}
	uc := createticket.NewUseCase(trackers, tickets, &testutil.MockTicketMemberRepository{}, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, broadcastutil.NoopBroadcast, ent)
	_, err := uc.Execute(context.Background(), createticket.Command{
		AccountID: "a-1", TrackerID: "tracker-1", Name: "Test", Description: "Desc",
	})
	var reached *billing.ErrLimitReached
	if !errors.As(err, &reached) {
		t.Fatalf("err = %v, want ErrLimitReached", err)
	}
}

func TestExecute_CountFailureSkipsWrite(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		CreateFn: func(_ context.Context, _ ticket.Ticket) (string, error) {
			t.Fatal("Create must not run when count fails")
			return "", nil
		},
	}
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error {
			return errors.New("count failed")
		},
	}
	uc := createticket.NewUseCase(trackers, tickets, &testutil.MockTicketMemberRepository{}, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, broadcastutil.NoopBroadcast, ent)
	if _, err := uc.Execute(context.Background(), createticket.Command{
		AccountID: "a-1", TrackerID: "tracker-1", Name: "Test", Description: "Desc",
	}); err == nil {
		t.Fatal("expected count failure")
	}
}

func TestExecute_UnlimitedAllowsCreate(t *testing.T) {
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
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error { return nil },
	}
	uc := createticket.NewUseCase(trackers, tickets, &testutil.MockTicketMemberRepository{}, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, broadcastutil.NoopBroadcast, ent)
	if _, err := uc.Execute(context.Background(), createticket.Command{
		AccountID: "a-1", TrackerID: "tracker-1", Name: "Test", Description: "Desc",
	}); err != nil {
		t.Fatal(err)
	}
}

func TestExecute_CancelledSkipsQuota(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		CreateFn: func(_ context.Context, tk ticket.Ticket) (string, error) {
			if tk.Status != ticket.StatusCancelled {
				t.Fatalf("status = %q", tk.Status)
			}
			return "ticket-1", nil
		},
	}
	ent := &testutil.MockEntitlementsService{}
	status := string(ticket.StatusCancelled)
	uc := createticket.NewUseCase(trackers, tickets, &testutil.MockTicketMemberRepository{}, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, broadcastutil.NoopBroadcast, ent)
	if _, err := uc.Execute(context.Background(), createticket.Command{
		AccountID: "a-1", TrackerID: "tracker-1", Name: "Test", Description: "Desc", Status: &status,
	}); err != nil {
		t.Fatal(err)
	}
	if ent.CheckCount != 0 {
		t.Fatalf("Check count = %d, want 0", ent.CheckCount)
	}
}

func TestExecute_DefaultThreadsDoNotConsumeThreadQuota(t *testing.T) {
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
	ent := &testutil.MockEntitlementsService{}
	uc := createticket.NewUseCase(trackers, tickets, &testutil.MockTicketMemberRepository{}, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, broadcastutil.NoopBroadcast, ent)
	if _, err := uc.Execute(context.Background(), createticket.Command{
		AccountID: "a-1", TrackerID: "tracker-1", Name: "Test", Description: "Desc",
	}); err != nil {
		t.Fatal(err)
	}
	if ent.LastCheck.Feature != billing.FeatureTickets {
		t.Fatalf("feature = %q, want tickets (SYSTEM defaults do not consume threads_per_ticket)", ent.LastCheck.Feature)
	}
}

func creatorTestRepos(deleted *string) (*testutil.MockTicketTrackerRepository, *testutil.MockTicketRepository) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		CreateFn: func(context.Context, ticket.Ticket) (string, error) { return "ticket-1", nil },
		ListThreadsFn: func(context.Context, string, int, int) ([]ticket.Thread, int, error) {
			return nil, 0, nil
		},
		CreateThreadFn: func(_ context.Context, th ticket.Thread) (string, error) { return "th-" + string(th.Type), nil },
		DeleteFn:       func(_ context.Context, id string) error { *deleted = id; return nil },
	}
	return trackers, tickets
}

func TestExecute_AssignsTheCreator(t *testing.T) {
	var deleted string
	trackers, tickets := creatorTestRepos(&deleted)
	var added []string
	members := &testutil.MockTicketMemberRepository{
		AddFn: func(_ context.Context, ticketID, accountID string) error {
			added = append(added, ticketID+"/"+accountID)
			return nil
		},
	}
	uc := createticket.NewUseCase(trackers, tickets, members, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, broadcastutil.NoopBroadcast, entitlementsOK())
	if _, err := uc.Execute(context.Background(), createticket.Command{AccountID: "a-1", TrackerID: "tr", Name: "n", Description: "d"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(added) != 1 || added[0] != "ticket-1/a-1" {
		t.Fatalf("members added = %v, want [ticket-1/a-1]", added)
	}
}

func TestExecute_UndoesTheTicketWhenTheCreatorCannotBeAssigned(t *testing.T) {
	var deleted string
	trackers, tickets := creatorTestRepos(&deleted)
	members := &testutil.MockTicketMemberRepository{
		AddFn: func(context.Context, string, string) error { return errors.New("db down") },
	}
	uc := createticket.NewUseCase(trackers, tickets, members, &testutil.MockTicketAgentRepository{}, &testutil.MockOrgAgentRepository{}, broadcastutil.NoopBroadcast, entitlementsOK())
	if _, err := uc.Execute(context.Background(), createticket.Command{AccountID: "a-1", TrackerID: "tr", Name: "n", Description: "d"}); err == nil {
		t.Fatal("expected an error")
	}
	if deleted != "ticket-1" {
		t.Fatalf("deleted = %q, want ticket-1", deleted)
	}
}
