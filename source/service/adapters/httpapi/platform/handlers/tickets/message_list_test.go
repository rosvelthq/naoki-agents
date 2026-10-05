package tickets

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/testorgscope"
	listmessages "naokiagents/service/core/application/usecases/tickets/resources/messages/list"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

type listMessagesRepo struct {
	fakeTicketRepo
	rows []ticket.Message
}

func (f *listMessagesRepo) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	return f.rows, len(f.rows), nil
}

// GET /v1/threads/{id}/messages exposes the human author as accountId (E8),
// omitted on rows no person wrote.
func TestListMessages_ExposesAccountID(t *testing.T) {
	acct := "acct-7"
	repo := &listMessagesRepo{
		fakeTicketRepo: fakeTicketRepo{
			thread: &ticket.Thread{ID: "th-1", TicketID: "t-1"},
			ticket: &ticket.Ticket{ID: "t-1", TicketTrackerID: "tr-1"},
		},
		rows: []ticket.Message{
			{ID: "u", Author: ticket.AuthorUser, AccountID: &acct, Message: "hi"},
			{ID: "a", Author: ticket.AuthorAgent, Message: "hello"},
		},
	}
	f := testorgscope.New()
	b := f.Builder()
	_ = di.AddScoped(b, func(di.Resolver) (output.PermissionEnforcer, error) { return &fakeMessageEnforcer{}, nil })
	_ = di.AddScoped(b, func(di.Resolver) (output.TicketRepository, error) { return repo, nil })
	_ = di.AddScoped(b, func(di.Resolver) (output.TicketTrackerRepository, error) {
		return &fakeTrackerRepo{tracker: &tickettracker.TicketTracker{ID: "tr-1", ProjectID: "prj-1"}}, nil
	})
	_ = di.AddScoped(b, func(di.Resolver) (*listmessages.UseCase, error) { return listmessages.NewUseCase(repo, nil), nil })

	req := httptest.NewRequest(http.MethodGet, "/v1/threads/th-1/messages", nil)
	req.SetPathValue("threadId", "th-1")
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
