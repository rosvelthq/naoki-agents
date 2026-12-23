package create_test

import (
	"context"
	"testing"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/usecases/testutil"
	createsession "naokiagents/service/core/application/usecases/tickets/resources/sessions/create"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
)

func TestExecute_HappyPath(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, id string) (*project.Project, error) {
			return &project.Project{ID: id}, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		ListByProjectFn: func(_ context.Context, _ string, _, _ int) ([]tickettracker.TicketTracker, int, error) {
			return []tickettracker.TicketTracker{{ID: "tracker-1"}}, 1, nil
		},
	}

	var created ticket.Ticket
	tickets := &testutil.MockTicketRepository{
		CreateFn: func(_ context.Context, tk ticket.Ticket) (string, error) {
			created = tk
			return "session-1", nil
		},
		CreateThreadFn: func(_ context.Context, th ticket.Thread) (string, error) {
			switch th.Type {
			case ticket.ThreadChat:
				return "chat-thread-1", nil
			case ticket.ThreadSystem:
				return "system-thread-1", nil
			case ticket.ThreadDiscussion:
				return "discussion-thread-1", nil
			default:
				t.Fatalf("unexpected thread type %q", th.Type)
				return "", nil
			}
		},
		ListThreadsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Thread, int, error) {
			return nil, 0, nil
		},
	}

	var ensuredTicket, ensuredChat string
	sessionState := &testutil.MockSessionStateRepository{
		EnsureFn: func(_ context.Context, ticketID, chatID string) error {
			ensuredTicket, ensuredChat = ticketID, chatID
			return nil
		},
	}

	uc := createsession.NewUseCase(
		projects, trackers, tickets,
		&testutil.MockTicketMemberRepository{},
		sessionState,
		broadcastutil.NoopBroadcast,
	)

	resp, err := uc.Execute(context.Background(), createsession.Command{
		AccountID: "acct-1",
		ProjectID: "proj-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.ID != "session-1" {
		t.Errorf("ID = %q, want session-1", resp.ID)
	}
	if resp.Status != "IN_PROGRESS" {
		t.Errorf("Status = %q, want IN_PROGRESS", resp.Status)
	}
	if created.Kind != ticket.KindInteractive {
		t.Errorf("Kind = %q, want INTERACTIVE", created.Kind)
	}
	if ensuredTicket != "session-1" || ensuredChat != "chat-thread-1" {
		t.Errorf("Ensure(%q, %q), want (session-1, chat-thread-1)", ensuredTicket, ensuredChat)
	}
}

func TestExecute_RejectsMissingAccountID(t *testing.T) {
	uc := createsession.NewUseCase(
		&testutil.MockProjectRepository{},
		&testutil.MockTicketTrackerRepository{},
		&testutil.MockTicketRepository{},
		&testutil.MockTicketMemberRepository{},
		&testutil.MockSessionStateRepository{},
		broadcastutil.NoopBroadcast,
	)
	_, err := uc.Execute(context.Background(), createsession.Command{ProjectID: "proj-1"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_RejectsProjectWithoutTracker(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, id string) (*project.Project, error) {
			return &project.Project{ID: id}, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		ListByProjectFn: func(_ context.Context, _ string, _, _ int) ([]tickettracker.TicketTracker, int, error) {
			return nil, 0, nil
		},
	}
	uc := createsession.NewUseCase(
		projects, trackers,
		&testutil.MockTicketRepository{},
		&testutil.MockTicketMemberRepository{},
		&testutil.MockSessionStateRepository{},
		broadcastutil.NoopBroadcast,
	)
	_, err := uc.Execute(context.Background(), createsession.Command{
		AccountID: "acct-1",
		ProjectID: "proj-1",
	})
	if err == nil {
		t.Fatal("expected error when project has no tracker")
	}
}

func TestNewUseCase_PanicsOnNilRequired(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = createsession.NewUseCase(nil, &testutil.MockTicketTrackerRepository{}, &testutil.MockTicketRepository{}, &testutil.MockTicketMemberRepository{}, &testutil.MockSessionStateRepository{}, broadcastutil.NoopBroadcast)
}

func TestExecute_AllowsProjectWithoutLinkedRepositories(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, id string) (*project.Project, error) {
			return &project.Project{ID: id}, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		ListByProjectFn: func(_ context.Context, _ string, _, _ int) ([]tickettracker.TicketTracker, int, error) {
			return []tickettracker.TicketTracker{{ID: "tracker-1"}}, 1, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		CreateFn: func(_ context.Context, _ ticket.Ticket) (string, error) {
			return "session-2", nil
		},
		CreateThreadFn: func(_ context.Context, th ticket.Thread) (string, error) {
			switch th.Type {
			case ticket.ThreadChat:
				return "chat-2", nil
			case ticket.ThreadSystem, ticket.ThreadDiscussion:
				return "th-" + string(th.Type), nil
			default:
				t.Fatalf("unexpected thread type %q", th.Type)
				return "", nil
			}
		},
	}

	uc := createsession.NewUseCase(
		projects, trackers, tickets,
		&testutil.MockTicketMemberRepository{},
		&testutil.MockSessionStateRepository{},
		broadcastutil.NoopBroadcast,
	)

	resp, err := uc.Execute(context.Background(), createsession.Command{
		AccountID: "acct-1",
		ProjectID: "proj-no-repos",
	})
	if err != nil {
		t.Fatalf("create must not require linked repositories: %v", err)
	}
	if resp.ID != "session-2" {
		t.Errorf("ID = %q, want session-2", resp.ID)
	}
}

func TestExecute_NamesTheSessionFromWhatTheUserWrote(t *testing.T) {
	cases := []struct {
		name, gotName, gotDesc, wantName, wantDesc string
	}{
		{"user text wins", "Fix the navigation", "  Fix the navigation bar on mobile  ", "Fix the navigation", "Fix the navigation bar on mobile"},
		{"blank keeps the defaults", " ", "", "New session", "Interactive workspace session"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var created ticket.Ticket
			uc := createsession.NewUseCase(
				&testutil.MockProjectRepository{GetByIDFn: func(_ context.Context, id string) (*project.Project, error) {
					return &project.Project{ID: id}, nil
				}},
				&testutil.MockTicketTrackerRepository{ListByProjectFn: func(context.Context, string, int, int) ([]tickettracker.TicketTracker, int, error) {
					return []tickettracker.TicketTracker{{ID: "tracker-1"}}, 1, nil
				}},
				&testutil.MockTicketRepository{
					CreateFn:       func(_ context.Context, tk ticket.Ticket) (string, error) { created = tk; return "s-1", nil },
					CreateThreadFn: func(context.Context, ticket.Thread) (string, error) { return "th", nil },
					ListThreadsFn:  func(context.Context, string, int, int) ([]ticket.Thread, int, error) { return nil, 0, nil },
				},
				&testutil.MockTicketMemberRepository{},
				&testutil.MockSessionStateRepository{},
				broadcastutil.NoopBroadcast,
			)
			if _, err := uc.Execute(context.Background(), createsession.Command{
				AccountID: "acct-1", ProjectID: "proj-1", Name: tc.gotName, Description: tc.gotDesc,
			}); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if created.Name != tc.wantName || created.Description != tc.wantDesc {
				t.Errorf("created = %q / %q, want %q / %q", created.Name, created.Description, tc.wantName, tc.wantDesc)
			}
		})
	}
}
