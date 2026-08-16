package create_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/testutil"
	createthread "naokiagents/service/core/application/usecases/tickets/resources/threads/create"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
)

func TestExecute_HappyPath(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "t-1", TicketTrackerID: "tracker-1"}, nil
		},
		CreateThreadFn: func(_ context.Context, th ticket.Thread) (string, error) {
			if th.TicketID != "t-1" {
				t.Errorf("TicketID = %q, want %q", th.TicketID, "t-1")
			}
			if th.Type != ticket.ThreadDiscussion {
				t.Errorf("Type = %q, want %q", th.Type, ticket.ThreadDiscussion)
			}
			return "thread-1", nil
		},
	}

	uc := createthread.NewUseCase(trackers, tickets, &testutil.MockEntitlementsService{})
	resp, err := uc.Execute(context.Background(), createthread.Command{
		TicketID: "t-1",
		Type:     string(ticket.ThreadDiscussion),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "thread-1" {
		t.Errorf("ID = %q, want %q", resp.ID, "thread-1")
	}
}

// A thread may be created with no agent (empty assigned-agent id → nil, not an
// empty string into the UUID column) and any number of human members.
func TestExecute_NoAgentMultipleMembers(t *testing.T) {
	empty := ""
	added := []string{}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "t-1", TicketTrackerID: "tracker-1"}, nil
		},
		CreateThreadFn: func(_ context.Context, th ticket.Thread) (string, error) {
			if th.AssignedAgentID != nil {
				t.Errorf("AssignedAgentID = %v, want nil", *th.AssignedAgentID)
			}
			return "thread-1", nil
		},
		AddThreadMemberFn: func(_ context.Context, threadID, accountID string) error {
			if threadID != "thread-1" {
				t.Errorf("threadID = %q, want %q", threadID, "thread-1")
			}
			added = append(added, accountID)
			return nil
		},
	}

	uc := createthread.NewUseCase(trackers, tickets, &testutil.MockEntitlementsService{})
	_, err := uc.Execute(context.Background(), createthread.Command{
		TicketID:        "t-1",
		Type:            string(ticket.ThreadDiscussion),
		AssignedAgentID: &empty,
		MemberIDs:       []string{"acc-1", "acc-2", ""},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(added) != 2 || added[0] != "acc-1" || added[1] != "acc-2" {
		t.Fatalf("added members = %v, want [acc-1 acc-2]", added)
	}
}

func TestExecute_SystemRejected(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "t-1", TicketTrackerID: "tracker-1"}, nil
		},
		CreateThreadFn: func(_ context.Context, _ ticket.Thread) (string, error) {
			t.Fatal("CreateThread must not be called for SYSTEM")
			return "", nil
		},
	}

	ent := &testutil.MockEntitlementsService{}
	uc := createthread.NewUseCase(trackers, tickets, ent)
	_, err := uc.Execute(context.Background(), createthread.Command{
		TicketID: "t-1",
		Type:     string(ticket.ThreadSystem),
	})
	if !errors.Is(err, ticket.ErrSystemThreadHTTPCreate) {
		t.Fatalf("err = %v, want ErrSystemThreadHTTPCreate", err)
	}
	if ent.CheckCount != 0 {
		t.Fatalf("Check count = %d, want 0", ent.CheckCount)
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
		CreateThreadFn: func(_ context.Context, _ ticket.Thread) (string, error) {
			return "", errors.New("db error")
		},
	}

	uc := createthread.NewUseCase(trackers, tickets, &testutil.MockEntitlementsService{})
	_, err := uc.Execute(context.Background(), createthread.Command{
		TicketID: "t-1",
		Type:     string(ticket.ThreadDiscussion),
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
	createthread.NewUseCase(nil, nil, nil)
}

func TestExecute_ChecksThreadsBeforeWrite(t *testing.T) {
	var order []string
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "t-1", TicketTrackerID: "tracker-1"}, nil
		},
		CreateThreadFn: func(_ context.Context, _ ticket.Thread) (string, error) {
			order = append(order, "write")
			return "thread-1", nil
		},
	}
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error {
			order = append(order, "check")
			return nil
		},
	}
	uc := createthread.NewUseCase(trackers, tickets, ent)
	if _, err := uc.Execute(context.Background(), createthread.Command{
		TicketID: "t-1", Type: string(ticket.ThreadDiscussion),
	}); err != nil {
		t.Fatal(err)
	}
	if len(order) != 2 || order[0] != "check" || order[1] != "write" {
		t.Fatalf("order = %v, want [check write]", order)
	}
	if ent.LastCheck.OrganizationID != "org-1" || ent.LastCheck.Feature != billing.FeatureThreadsPerTicket || ent.LastCheck.Requested != 1 || ent.LastCheck.SubjectID != "t-1" {
		t.Fatalf("check = %#v", ent.LastCheck)
	}
}

func TestExecute_LimitReachedSkipsWrite(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "t-1", TicketTrackerID: "tracker-1"}, nil
		},
		CreateThreadFn: func(_ context.Context, _ ticket.Thread) (string, error) {
			t.Fatal("CreateThread must not run when threads are full")
			return "", nil
		},
	}
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error {
			return billing.LimitReached(billing.FeatureThreadsPerTicket, 3, 3)
		},
	}
	uc := createthread.NewUseCase(trackers, tickets, ent)
	_, err := uc.Execute(context.Background(), createthread.Command{
		TicketID: "t-1", Type: string(ticket.ThreadDiscussion),
	})
	var reached *billing.ErrLimitReached
	if !errors.As(err, &reached) {
		t.Fatalf("err = %v, want ErrLimitReached", err)
	}
}

func TestExecute_CountFailureSkipsWrite(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "t-1", TicketTrackerID: "tracker-1"}, nil
		},
		CreateThreadFn: func(_ context.Context, _ ticket.Thread) (string, error) {
			t.Fatal("CreateThread must not run when count fails")
			return "", nil
		},
	}
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error {
			return errors.New("count failed")
		},
	}
	uc := createthread.NewUseCase(trackers, tickets, ent)
	if _, err := uc.Execute(context.Background(), createthread.Command{
		TicketID: "t-1", Type: string(ticket.ThreadDiscussion),
	}); err == nil {
		t.Fatal("expected count failure")
	}
}

func TestExecute_UnlimitedAllowsCreate(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "t-1", TicketTrackerID: "tracker-1"}, nil
		},
		CreateThreadFn: func(_ context.Context, _ ticket.Thread) (string, error) {
			return "thread-1", nil
		},
	}
	ent := &testutil.MockEntitlementsService{
		CheckFn: func(context.Context, interfaces.EntitlementCheck) error { return nil },
	}
	uc := createthread.NewUseCase(trackers, tickets, ent)
	if _, err := uc.Execute(context.Background(), createthread.Command{
		TicketID: "t-1", Type: string(ticket.ThreadDiscussion),
	}); err != nil {
		t.Fatal(err)
	}
}
