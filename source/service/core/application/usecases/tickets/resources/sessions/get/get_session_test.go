package get_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	getsession "naokiagents/service/core/application/usecases/tickets/resources/sessions/get"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
)

// A standard (agentic-origin) ticket has no session at rest; reading provisions
// one lazily (CHAT thread + session state) and returns it. Kind no longer gates.
func TestExecute_ProvisionsStandardTicket(t *testing.T) {
	chatID := "thread-CHAT"
	ensured := false
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:              "ticket-1",
				Kind:            ticket.KindStandard,
				Status:          ticket.StatusInProgress,
				TicketTrackerID: "tracker-1",
				Origin:          &ticket.Origin{ThreadID: "assistant-1", Position: 4},
			}, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", ProjectID: "proj-1"}, nil
		},
	}
	sessionState := &testutil.MockSessionStateRepository{
		EnsureFn: func(_ context.Context, _, _ string) error { ensured = true; return nil },
		GetByTicketIDFn: func(_ context.Context, _ string) (*ticket.SessionState, error) {
			return &ticket.SessionState{TicketID: "ticket-1", ChatThreadID: &chatID}, nil
		},
	}

	uc := getsession.NewUseCase(trackers, tickets, &testutil.MockTicketMemberRepository{}, sessionState)
	resp, err := uc.Execute(context.Background(), getsession.Command{AccountID: "acct-1", TicketID: "ticket-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ensured {
		t.Fatal("session state was not ensured")
	}
	if resp.ChatThreadID != chatID {
		t.Fatalf("chat thread = %q, want %q", resp.ChatThreadID, chatID)
	}
	if resp.Origin == nil || resp.Origin.ThreadID != "assistant-1" || resp.Origin.Position != 4 {
		t.Fatalf("origin = %+v", resp.Origin)
	}
}

// Reading a session never gates on membership: any org user who can reach the
// ticket can view it (participation is only established by sending).
func TestExecute_NonMemberCanRead(t *testing.T) {
	chatID := "chat-1"
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:              "session-1",
				Kind:            ticket.KindInteractive,
				Status:          ticket.StatusInProgress,
				TicketTrackerID: "tracker-1",
			}, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", ProjectID: "proj-1"}, nil
		},
	}
	sessionState := &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(_ context.Context, _ string) (*ticket.SessionState, error) {
			return &ticket.SessionState{TicketID: "session-1", ChatThreadID: &chatID}, nil
		},
	}
	members := &testutil.MockTicketMemberRepository{
		ListAccountIDsByTicketIDFn: func(_ context.Context, _ string) ([]string, error) {
			return []string{"other"}, nil
		},
	}

	uc := getsession.NewUseCase(trackers, tickets, members, sessionState)
	resp, err := uc.Execute(context.Background(), getsession.Command{AccountID: "acct-1", TicketID: "session-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.AssignedMemberIDs) != 1 || resp.AssignedMemberIDs[0] != "other" {
		t.Fatalf("members = %v", resp.AssignedMemberIDs)
	}
}

func TestExecute_RejectsNotFound(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return nil, nil
		},
	}
	uc := getsession.NewUseCase(
		&testutil.MockTicketTrackerRepository{},
		tickets,
		&testutil.MockTicketMemberRepository{},
		&testutil.MockSessionStateRepository{},
	)
	_, err := uc.Execute(context.Background(), getsession.Command{AccountID: "acct-1", TicketID: "missing"})
	if !errors.Is(err, ticket.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestNewUseCase_PanicsOnNilRequired(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = getsession.NewUseCase(nil, &testutil.MockTicketRepository{}, &testutil.MockTicketMemberRepository{}, &testutil.MockSessionStateRepository{})
}

func TestExecute_HappyPath(t *testing.T) {
	chatID := "chat-1"
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:              "session-1",
				Kind:            ticket.KindInteractive,
				TicketTrackerID: "tracker-1",
				Name:            "New session",
				Status:          ticket.StatusInProgress,
				Substatus:       "IN_PROGRESS",
			}, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", ProjectID: "proj-1"}, nil
		},
	}
	sessionState := &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(_ context.Context, _ string) (*ticket.SessionState, error) {
			return &ticket.SessionState{
				TicketID:     "session-1",
				ChatThreadID: &chatID,
				TurnCount:    2,
			}, nil
		},
	}
	members := &testutil.MockTicketMemberRepository{
		ListAccountIDsByTicketIDFn: func(_ context.Context, _ string) ([]string, error) {
			return []string{"acct-1"}, nil
		},
	}

	uc := getsession.NewUseCase(trackers, tickets, members, sessionState)
	resp, err := uc.Execute(context.Background(), getsession.Command{AccountID: "acct-1", TicketID: "session-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ChatThreadID != chatID || resp.TurnCount != 2 {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestExecute_ExposesForkOrigin(t *testing.T) {
	chatID := "chat-1"
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			switch id {
			case "session-1":
				return &ticket.Ticket{ID: id, Kind: ticket.KindInteractive, Status: ticket.StatusInProgress, TicketTrackerID: "tracker-1"}, nil
			case "origin-1":
				return &ticket.Ticket{ID: id, Name: "Origin"}, nil
			default:
				return nil, nil
			}
		},
		ListRelationsFn: func(context.Context, string, int, int) ([]ticket.Relation, int, error) {
			return []ticket.Relation{{FromTicketID: "session-1", ToTicketID: "origin-1", Type: ticket.RelationForkedFrom, TurnID: "turn-1"}}, 1, nil
		},
	}
	uc := getsession.NewUseCase(
		&testutil.MockTicketTrackerRepository{GetByIDFn: func(context.Context, string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", ProjectID: "project-1"}, nil
		}},
		tickets,
		&testutil.MockTicketMemberRepository{},
		&testutil.MockSessionStateRepository{GetByTicketIDFn: func(context.Context, string) (*ticket.SessionState, error) {
			return &ticket.SessionState{ChatThreadID: &chatID}, nil
		}},
	)
	resp, err := uc.Execute(context.Background(), getsession.Command{AccountID: "acct-1", TicketID: "session-1"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.ForkedFrom == nil || resp.ForkedFrom.TicketID != "origin-1" || resp.ForkedFrom.Name != "Origin" || resp.ForkedFrom.TurnID != "turn-1" {
		t.Fatalf("forked from = %+v", resp.ForkedFrom)
	}
}
