package create_test

import (
	"context"
	"testing"
	"time"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/usecases/testutil"
	create "naokiagents/service/core/application/usecases/tickets/resources/commentpinmessages/create"
	"naokiagents/service/core/domain/commentpin"
)

func TestExecute_AppendsMessage(t *testing.T) {
	var got commentpin.Message
	tickets := &testutil.MockTicketRepository{
		GetCommentPinByIDFn: func(_ context.Context, id string) (*commentpin.Pin, error) {
			return &commentpin.Pin{ID: id, TicketID: "ticket-1"}, nil
		},
		CreateCommentPinMessageFn: func(_ context.Context, m commentpin.Message) (string, time.Time, error) {
			got = m
			return "msg-1", time.Now(), nil
		},
	}

	uc := create.NewUseCase(tickets, broadcastutil.NoopBroadcast)
	resp, err := uc.Execute(context.Background(), create.Command{AccountID: "acct-1", PinID: "pin-1", Text: "+1"})
	if err != nil {
		t.Fatalf("Execute error: %v", err)
	}
	if resp.ID != "msg-1" {
		t.Fatalf("ID = %q, want msg-1", resp.ID)
	}
	if got.Text != "+1" || got.PinID != "pin-1" {
		t.Fatalf("message not passed through: %+v", got)
	}
	if got.CreatedBy == nil || *got.CreatedBy != "acct-1" {
		t.Fatalf("CreatedBy = %v, want acct-1", got.CreatedBy)
	}
}

func TestExecute_Validates(t *testing.T) {
	uc := create.NewUseCase(&testutil.MockTicketRepository{}, broadcastutil.NoopBroadcast)
	if _, err := uc.Execute(context.Background(), create.Command{PinID: "pin-1"}); err == nil {
		t.Fatal("expected error for empty text")
	}
}
