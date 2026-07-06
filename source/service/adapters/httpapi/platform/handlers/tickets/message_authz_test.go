package tickets

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/testorgscope"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

type fakeMessageEnforcer struct {
	canInProjectErr error
	gotProjectID    string
}

func (f *fakeMessageEnforcer) Can(context.Context, string, string, string, string) error {
	return nil
}

func (f *fakeMessageEnforcer) CanInProject(_ context.Context, _, projectID, _, _ string) error {
	f.gotProjectID = projectID
	return f.canInProjectErr
}

func (f *fakeMessageEnforcer) IsOwner(context.Context, string, string) (bool, error) {
	return false, nil
}

type fakeTicketRepo struct {
	output.TicketRepository
	thread *ticket.Thread
	ticket *ticket.Ticket
}

func (f *fakeTicketRepo) GetThreadByID(context.Context, string) (*ticket.Thread, error) {
	return f.thread, nil
}

func (f *fakeTicketRepo) GetByID(context.Context, string) (*ticket.Ticket, error) {
	return f.ticket, nil
}

type fakeTrackerRepo struct {
	output.TicketTrackerRepository
	tracker *tickettracker.TicketTracker
}

func (f *fakeTrackerRepo) GetByID(context.Context, string) (*tickettracker.TicketTracker, error) {
	return f.tracker, nil
}

func messageRequest(method, body string, enforcer output.PermissionEnforcer, thread *ticket.Thread) *http.Request {
	f := testorgscope.New()
	di.Register[output.PermissionEnforcer](f.Container(), di.Scoped, func(*di.Scope) output.PermissionEnforcer {
		return enforcer
	})
	di.Register[output.TicketRepository](f.Container(), di.Scoped, func(*di.Scope) output.TicketRepository {
		return &fakeTicketRepo{
			thread: thread,
			ticket: &ticket.Ticket{ID: "t-1", TicketTrackerID: "tr-1"},
		}
	})
	di.Register[output.TicketTrackerRepository](f.Container(), di.Scoped, func(*di.Scope) output.TicketTrackerRepository {
		return &fakeTrackerRepo{tracker: &tickettracker.TicketTracker{ID: "tr-1", ProjectID: "prj-1"}}
	})

	req := httptest.NewRequest(method, "/v1/threads/th-1/messages", strings.NewReader(body))
	req.SetPathValue("threadId", "th-1")
	ctx := authctx.WithAccount(req.Context(), &auth.Account{ID: "a-1"})
	ctx = f.BindOrg(ctx, "o-1")
	return req.WithContext(ctx)
}

// Regression for the audit's live finding: POST/GET /v1/threads/{threadId}/messages
// had no permission check at all — any authenticated org member passed.

func TestCreateMessage_ForbiddenWithoutTicketsUpdate(t *testing.T) {
	enf := &fakeMessageEnforcer{canInProjectErr: output.ErrForbidden}
	rec := httptest.NewRecorder()
	NewHandler().CreateMessage(rec, messageRequest(http.MethodPost, `{"message":"hi"}`, enf, &ticket.Thread{ID: "th-1", TicketID: "t-1"}))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("code = %d, want 403", rec.Code)
	}
	if enf.gotProjectID != "prj-1" {
		t.Fatalf("enforcer checked project %q, want prj-1", enf.gotProjectID)
	}
}

func TestListMessages_ForbiddenWithoutTicketsRead(t *testing.T) {
	enf := &fakeMessageEnforcer{canInProjectErr: output.ErrForbidden}
	rec := httptest.NewRecorder()
	NewHandler().ListMessages(rec, messageRequest(http.MethodGet, "", enf, &ticket.Thread{ID: "th-1", TicketID: "t-1"}))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("code = %d, want 403", rec.Code)
	}
	if enf.gotProjectID != "prj-1" {
		t.Fatalf("enforcer checked project %q, want prj-1", enf.gotProjectID)
	}
}

func TestCreateMessage_UnknownThreadIs404(t *testing.T) {
	rec := httptest.NewRecorder()
	NewHandler().CreateMessage(rec, messageRequest(http.MethodPost, `{"message":"hi"}`, &fakeMessageEnforcer{}, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("code = %d, want 404", rec.Code)
	}
}

func TestListMessages_UnknownThreadIs404(t *testing.T) {
	rec := httptest.NewRecorder()
	NewHandler().ListMessages(rec, messageRequest(http.MethodGet, "", &fakeMessageEnforcer{}, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("code = %d, want 404", rec.Code)
	}
}
