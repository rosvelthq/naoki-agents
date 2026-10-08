package create_test

import (
	"context"
	"testing"
	"time"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/usecases/testutil"
	create "naokiagents/service/core/application/usecases/tickets/resources/commentpins/create"
	"naokiagents/service/core/domain/commentpin"
)

func TestExecute_CreatesPinWithFirstMessage(t *testing.T) {
	var got commentpin.Pin
	ctx := &commentpin.Context{Component: "Hero", Text: "Welcome"}
	tickets := &testutil.MockTicketRepository{
		CreateCommentPinFn: func(_ context.Context, p commentpin.Pin) (string, time.Time, error) {
			got = p
			return "pin-1", time.Now(), nil
		},
	}

	uc := create.NewUseCase(tickets, broadcastutil.NoopBroadcast)
	resp, err := uc.Execute(context.Background(), create.Command{
		AccountID:    "acct-1",
		TicketID:     "ticket-1",
		Route:        "/",
		Context:      ctx,
		Selector:     "#hero > button",
		Label:        "<button>",
		FirstMessage: "looks off",
	})
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}
	if resp.ID != "pin-1" {
		t.Fatalf("ID = %q, want pin-1", resp.ID)
	}
	if got.TicketID != "ticket-1" || got.Selector != "#hero > button" {
		t.Fatalf("pin fields not passed through: %+v", got)
	}
	if got.Context == nil || got.Context.Component != "Hero" || got.Context.Text != "Welcome" {
		t.Fatalf("context not passed through: %#v", got.Context)
	}
	if len(got.Messages) != 1 || got.Messages[0].Text != "looks off" {
		t.Fatalf("first message not set: %+v", got.Messages)
	}
	if got.CreatedBy == nil || *got.CreatedBy != "acct-1" {
		t.Fatalf("CreatedBy = %v, want acct-1", got.CreatedBy)
	}
}

func TestExecute_ValidatesRequiredFields(t *testing.T) {
	uc := create.NewUseCase(&testutil.MockTicketRepository{}, broadcastutil.NoopBroadcast)
	_, err := uc.Execute(context.Background(), create.Command{TicketID: "ticket-1", Route: "/"})
	if err == nil {
		t.Fatal("expected validation error for missing selector/message")
	}
}
