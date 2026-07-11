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

func TestExecute_RejectsStandardTicket(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:              "ticket-1",
				Kind:            ticket.KindStandard,
				TicketTrackerID: "tracker-1",
			}, nil
		},
	}
	uc := getsession.NewUseCase(
		&testutil.MockTicketTrackerRepository{},
		tickets,
		&testutil.MockTicketMemberRepository{},
		&testutil.MockSessionStateRepository{},
	)

	_, err := uc.Execute(context.Background(), getsession.Command{AccountID: "acct-1", TicketID: "ticket-1"})
	if !errors.Is(err, ticket.ErrNotInteractive) {
		t.Fatalf("expected ErrNotInteractive, got %v", err)
	}
}

func TestExecute_RejectsNonMember(t *testing.T) {
	chatID := "chat-1"
	worklogID := "worklog-1"
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:              "session-1",
				Kind:            ticket.KindInteractive,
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
			return &ticket.SessionState{
				TicketID:        "session-1",
				ChatThreadID:    &chatID,
				WorklogThreadID: &worklogID,
			}, nil
		},
	}
	members := &testutil.MockTicketMemberRepository{
		ListAccountIDsByTicketIDFn: func(_ context.Context, _ string) ([]string, error) {
			return []string{"other"}, nil
		},
	}

	uc := getsession.NewUseCase(trackers, tickets, members, sessionState)
	_, err := uc.Execute(context.Background(), getsession.Command{AccountID: "acct-1", TicketID: "session-1"})
	if !errors.Is(err, ticket.ErrNotMember) {
		t.Fatalf("expected ErrNotMember, got %v", err)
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
	worklogID := "worklog-1"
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
				TicketID:        "session-1",
				ChatThreadID:    &chatID,
				WorklogThreadID: &worklogID,
				TurnCount:       2,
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
	if resp.ChatThreadID != chatID || resp.WorklogThreadID != worklogID || resp.TurnCount != 2 {
		t.Fatalf("unexpected response: %+v", resp)
	}
}
