package sessions

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/testorgscope"
	"naokiagents/service/core/application/usecases/testutil"
	getsession "naokiagents/service/core/application/usecases/tickets/resources/sessions/get"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

// GET /v1/sessions/{ticketId}/messages exposes the human author as accountId
// (E8), omitted on rows no person wrote.
func TestListMessages_ExposesAccountID(t *testing.T) {
	acct, chatID := "acct-7", "chat-1"
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(context.Context, string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "t-1", TicketTrackerID: "tr-1", Status: ticket.StatusInProgress}, nil
		},
		ListThreadsFn: func(context.Context, string, int, int) ([]ticket.Thread, int, error) {
			return []ticket.Thread{{ID: chatID, TicketID: "t-1", Type: ticket.ThreadChat}}, 1, nil
		},
		ListMessagesFn: func(_ context.Context, threadID string, _, _ int) ([]ticket.Message, int, error) {
			if threadID != chatID {
				t.Errorf("listed thread %q, want %q", threadID, chatID)
			}
			return []ticket.Message{
				{ID: "u", Author: ticket.AuthorUser, AccountID: &acct, Message: "hi"},
				{ID: "a", Author: ticket.AuthorAgent, Message: "hello"},
			}, 2, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(context.Context, string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tr-1", ProjectID: "prj-1"}, nil
		},
	}
	state := &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(context.Context, string) (*ticket.SessionState, error) {
			return &ticket.SessionState{TicketID: "t-1", ChatThreadID: &chatID}, nil
		},
	}

	f := testorgscope.New()
	b := f.Builder()
	_ = di.AddScoped(b, func(di.Resolver) (output.TicketRepository, error) { return tickets, nil })
	_ = di.AddScoped(b, func(di.Resolver) (output.SessionStateRepository, error) { return state, nil })
	_ = di.AddScoped(b, func(di.Resolver) (*getsession.UseCase, error) {
		return getsession.NewUseCase(trackers, tickets, &testutil.MockTicketMemberRepository{}, state), nil
	})

	req := httptest.NewRequest(http.MethodGet, "/v1/sessions/t-1/messages", nil)
	req.SetPathValue("ticketId", "t-1")
	ctx := authctx.WithAccount(req.Context(), &auth.Account{ID: "a-1"})
	rec := httptest.NewRecorder()
	NewHandler().ListMessages(rec, req.WithContext(f.BindOrg(ctx, "o-1")))
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d, body %s", rec.Code, rec.Body)
	}
	var out struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Items) != 2 || out.Items[0]["accountId"] != acct {
		t.Fatalf("items = %v, want accountId %s on the user row", out.Items, acct)
	}
	if _, has := out.Items[1]["accountId"]; has {
		t.Fatalf("agent row has accountId: %v", out.Items[1])
	}
}
