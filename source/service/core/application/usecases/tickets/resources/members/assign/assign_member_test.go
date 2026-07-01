package assign_test

import (
	"context"
	"errors"
	"testing"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/usecases/testutil"
	assignmember "naokiagents/service/core/application/usecases/tickets/resources/members/assign"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
)

func trackerRepo() *testutil.MockTicketTrackerRepository {
	return &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", ProjectID: "project-1"}, nil
		},
	}
}

func ticketRepo() *testutil.MockTicketRepository {
	return &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "t-1", TicketTrackerID: "tracker-1"}, nil
		},
	}
}

func TestExecute_AssignsProjectMember(t *testing.T) {
	added := ""
	members := &testutil.MockProjectMemberRepository{
		GetFn: func(_ context.Context, projectID, accountID string) (*project.Member, error) {
			if projectID != "project-1" {
				t.Errorf("projectID = %q", projectID)
			}
			return &project.Member{AccountID: accountID, ProjectID: projectID}, nil
		},
	}
	ticketMembers := &testutil.MockTicketMemberRepository{
		AddFn: func(_ context.Context, _, accountID string) error {
			added = accountID
			return nil
		},
		ListAccountIDsByTicketIDFn: func(_ context.Context, _ string) ([]string, error) {
			return []string{"acct-1"}, nil
		},
	}

	uc := assignmember.NewUseCase(trackerRepo(), ticketRepo(), members, ticketMembers, broadcastutil.NoopBroadcast)
	resp, err := uc.Execute(context.Background(), assignmember.Command{TicketID: "t-1", AccountID: "acct-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if added != "acct-1" {
		t.Fatalf("added = %q, want acct-1", added)
	}
	if len(resp.AccountIDs) != 1 || resp.AccountIDs[0] != "acct-1" {
		t.Fatalf("AccountIDs = %v", resp.AccountIDs)
	}
}

func TestExecute_RejectsNonProjectMember(t *testing.T) {
	members := &testutil.MockProjectMemberRepository{
		GetFn: func(_ context.Context, _, _ string) (*project.Member, error) {
			return nil, nil
		},
	}
	ticketMembers := &testutil.MockTicketMemberRepository{
		AddFn: func(_ context.Context, _, _ string) error {
			t.Fatal("Add should not be called for a non-member")
			return nil
		},
	}

	uc := assignmember.NewUseCase(trackerRepo(), ticketRepo(), members, ticketMembers, broadcastutil.NoopBroadcast)
	_, err := uc.Execute(context.Background(), assignmember.Command{TicketID: "t-1", AccountID: "acct-9"})
	if !errors.Is(err, ticket.ErrAssigneeNotProjectMember) {
		t.Fatalf("err = %v, want ErrAssigneeNotProjectMember", err)
	}
}

func TestExecute_RequiresAccountID(t *testing.T) {
	uc := assignmember.NewUseCase(trackerRepo(), ticketRepo(), &testutil.MockProjectMemberRepository{}, &testutil.MockTicketMemberRepository{}, broadcastutil.NoopBroadcast)
	_, err := uc.Execute(context.Background(), assignmember.Command{TicketID: "t-1"})
	if err == nil {
		t.Fatal("expected error for empty accountID")
	}
}
