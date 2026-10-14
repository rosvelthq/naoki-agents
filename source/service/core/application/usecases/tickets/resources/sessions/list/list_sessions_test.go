package list_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	listsessions "naokiagents/service/core/application/usecases/tickets/resources/sessions/list"
	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/domain/ticket"
)

func TestExecute_RejectsMissingProjectID(t *testing.T) {
	uc := listsessions.NewUseCase(
		&testutil.MockProjectRepository{},
		&testutil.MockTicketRepository{},
		&testutil.MockTicketMemberRepository{},
		&testutil.MockSessionStateRepository{},
	)
	_, err := uc.Execute(context.Background(), listsessions.Command{AccountID: "acct-1"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestNewUseCase_PanicsOnNilRequired(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = listsessions.NewUseCase(nil, &testutil.MockTicketRepository{}, &testutil.MockTicketMemberRepository{}, &testutil.MockSessionStateRepository{})
}

func TestExecute_ListInteractiveSessions(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByIDFn: func(_ context.Context, id string) (*project.Project, error) {
			return &project.Project{ID: id}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			if id == "origin-1" {
				return &ticket.Ticket{ID: id, Name: "Origin"}, nil
			}
			return nil, nil
		},
		ListByProjectAndKindFn: func(_ context.Context, _ string, kind ticket.Kind, _, _ int) ([]ticket.Ticket, int, error) {
			if kind != ticket.KindInteractive {
				t.Fatalf("kind = %q, want INTERACTIVE", kind)
			}
			return []ticket.Ticket{
				{
					ID:        "session-1",
					Kind:      ticket.KindInteractive,
					Name:      "Mine",
					Status:    ticket.StatusInProgress,
					Substatus: "IN_PROGRESS",
					Origin:    &ticket.Origin{ThreadID: "assistant-1", Position: 5},
				},
				{
					ID:        "session-2",
					Kind:      ticket.KindInteractive,
					Name:      "Other",
					Status:    ticket.StatusInProgress,
					Substatus: "IN_PROGRESS",
				},
			}, 2, nil
		},
		ListRelationsFn: func(_ context.Context, id string, _, _ int) ([]ticket.Relation, int, error) {
			if id == "session-1" {
				return []ticket.Relation{{FromTicketID: id, ToTicketID: "origin-1", Type: ticket.RelationForkedFrom, TurnID: "turn-1"}}, 1, nil
			}
			return nil, 0, nil
		},
	}
	members := &testutil.MockTicketMemberRepository{
		ListAccountIDsByTicketIDFn: func(_ context.Context, ticketID string) ([]string, error) {
			if ticketID == "session-1" {
				return []string{"acct-1"}, nil
			}
			return []string{"other"}, nil
		},
	}
	sessionState := &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(_ context.Context, _ string) (*ticket.SessionState, error) {
			return &ticket.SessionState{TurnCount: 3}, nil
		},
	}

	uc := listsessions.NewUseCase(projects, tickets, members, sessionState)
	resp, err := uc.Execute(context.Background(), listsessions.Command{
		AccountID: "acct-1",
		ProjectID: "proj-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Total != 1 || len(resp.Items) != 1 {
		t.Fatalf("items = %d total = %d, want 1/1", len(resp.Items), resp.Total)
	}
	if resp.Items[0].ID != "session-1" {
		t.Errorf("ID = %q, want session-1", resp.Items[0].ID)
	}
	if resp.Items[0].TurnCount != 3 {
		t.Errorf("TurnCount = %d, want 3", resp.Items[0].TurnCount)
	}
	if got := resp.Items[0].ForkedFrom; got == nil || got.TicketID != "origin-1" || got.Name != "Origin" || got.TurnID != "turn-1" {
		t.Errorf("ForkedFrom = %+v", got)
	}
	if got := resp.Items[0].Origin; got == nil || got.ThreadID != "assistant-1" || got.Position != 5 {
		t.Errorf("Origin = %+v", got)
	}
}
