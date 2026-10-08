package list_test

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/testutil"
	list "naokiagents/service/core/application/usecases/tickets/resources/commentpins/list"
	"naokiagents/service/core/domain/commentpin"
)

func TestExecute_ReturnsPinsWithMessages(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		ListCommentPinsFn: func(_ context.Context, ticketID string, _, _ int) ([]commentpin.Pin, int, error) {
			return []commentpin.Pin{{
				ID:       "pin-1",
				TicketID: ticketID,
				Route:    "/",
				Selector: "#x",
				Context:  &commentpin.Context{Component: "Card", Text: "hello"},
				Messages: []commentpin.Message{{ID: "m-1", Text: "hi", CreatedAt: time.Now()}},
			}}, 1, nil
		},
	}

	uc := list.NewUseCase(tickets)
	resp, err := uc.Execute(context.Background(), list.Command{TicketID: "ticket-1"})
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}
	if resp.Total != 1 || len(resp.Items) != 1 {
		t.Fatalf("unexpected result: total=%d items=%d", resp.Total, len(resp.Items))
	}
	if len(resp.Items[0].Messages) != 1 || resp.Items[0].Messages[0].Text != "hi" {
		t.Fatalf("messages not mapped: %+v", resp.Items[0].Messages)
	}
	if resp.Items[0].Context == nil || resp.Items[0].Context.Component != "Card" {
		t.Fatalf("context not mapped: %#v", resp.Items[0].Context)
	}
}

func TestExecute_RequiresTicketID(t *testing.T) {
	uc := list.NewUseCase(&testutil.MockTicketRepository{})
	if _, err := uc.Execute(context.Background(), list.Command{}); err == nil {
		t.Fatal("expected error for missing ticket id")
	}
}
