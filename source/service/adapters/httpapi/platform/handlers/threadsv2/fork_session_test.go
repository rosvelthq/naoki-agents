package threadsv2

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/usecases/testutil"
	forksession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/fork"
	rewindsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/rewind"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

const forkSessionPath = "/v2/threads/" + threadID + "/fork-session"

type handlerTurnResolver struct {
	turn interfaces.SessionFinishedTurn
	err  error
}

func (r handlerTurnResolver) ResolveFinishedTurn(context.Context, string, string, string) (interfaces.SessionFinishedTurn, error) {
	return r.turn, r.err
}

func (e *env) withForkSession(resolver handlerTurnResolver, busy bool) *env {
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, OrganizationID: orgID, TicketTrackerID: "tr-1", Kind: ticket.KindInteractive, Status: ticket.StatusInProgress, Name: "Origin"}, nil
		},
		CreateFn: func(context.Context, ticket.Ticket) (string, error) {
			return "0190a000-0000-7000-8000-0000000000f2", nil
		},
		AddRelationFn: func(context.Context, ticket.Relation) (string, error) { return "rel-1", nil },
	}
	state := &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(_ context.Context, id string) (*ticket.SessionState, error) {
			chat := threadID
			return &ticket.SessionState{TicketID: id, ChatThreadID: &chat}, nil
		},
		AcquireSendLeaseFn: func(context.Context, string, string, string, time.Duration) (ticket.SessionLeaseAcquireResult, error) {
			if busy {
				return ticket.SessionLeaseBusy, nil
			}
			return ticket.SessionLeaseAcquired, nil
		},
	}
	e.forkSession = forksession.NewUseCase(
		&testutil.MockTicketTrackerRepository{GetByIDFn: func(context.Context, string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tr-1", ProjectID: projectID}, nil
		}},
		tickets,
		&testutil.MockTicketMemberRepository{},
		state,
		e.conv,
		resolver,
		&testutil.MockVCSRepositoryLinkRepository{ListByProjectWithRepoFn: func(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) { return nil, nil }},
		&testutil.MockVCSInstallationRepository{},
		&testutil.MockVCSProviderRegistry{ForInstallationFn: func(context.Context, string) (output.VCSProvider, error) { return nil, errors.New("unexpected") }},
		broadcastutil.NoopBroadcast,
		forksession.Options{},
	)
	return e
}

func (e *env) postForkSession(body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.handler.ForkSession(rec, e.requestWith(http.MethodPost, forkSessionPath, body))
	return rec
}

func TestForkSessionReturnsContract(t *testing.T) {
	e := newEnv(ticketThreadType()).allowAll().withForkSession(handlerTurnResolver{
		turn: interfaces.SessionFinishedTurn{Position: 3, HeadSHA: rewindSHA},
	}, false)
	rec := e.postForkSession(fmt.Sprintf(`{"turnId":%q}`, turnID))
	if rec.Code != http.StatusCreated {
		t.Fatalf("code = %d, body %s", rec.Code, rec.Body)
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"ticketId":     "0190a000-0000-7000-8000-0000000000f2",
		"chatThreadId": forkID,
		"name":         "Origin (fork)",
		"branch":       "naoki/exec/0190a000-0000-7000-8000-0000000000f2/1",
		"headSha":      nil,
	}
	if len(out) != len(want) {
		t.Fatalf("body = %s", rec.Body)
	}
	for key, value := range want {
		if out[key] != value {
			t.Errorf("%s = %#v, want %#v", key, out[key], value)
		}
	}
}

func TestForkSessionStatusCodes(t *testing.T) {
	cases := []struct {
		name string
		typ  string
		body string
		busy bool
		err  error
		code int
		want string
	}{
		{name: "busy", body: fmt.Sprintf(`{"turnId":%q}`, turnID), busy: true, code: http.StatusConflict, want: `{"error":"busy"}`},
		{name: "unfinished", body: fmt.Sprintf(`{"turnId":%q}`, turnID), err: rewindsession.ErrTurnNotFinished, code: http.StatusNotFound, want: `{"error":"turn not found"}`},
		{name: "invalid turn id", body: `{"turnId":"turn-1"}`, code: http.StatusNotFound, want: `{"error":"turn not found"}`},
		{name: "bad body", body: `{"turnId":1}`, code: http.StatusBadRequest},
		{name: "unknown field", body: fmt.Sprintf(`{"turnId":%q,"x":1}`, turnID), code: http.StatusBadRequest},
		{name: "assistant thread", typ: "assistant", body: fmt.Sprintf(`{"turnId":%q}`, turnID), code: http.StatusNotFound, want: `{"error":"thread not found"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			typ := ticketThreadType()
			if tc.typ == "assistant" {
				typ = assistantThreadType()
			}
			e := newEnv(typ).allowAll().withForkSession(handlerTurnResolver{turn: interfaces.SessionFinishedTurn{Position: 3}, err: tc.err}, tc.busy)
			rec := e.postForkSession(tc.body)
			if rec.Code != tc.code {
				t.Fatalf("code = %d, want %d; body %s", rec.Code, tc.code, rec.Body)
			}
			if tc.want != "" && strings.TrimSpace(rec.Body.String()) != tc.want {
				t.Fatalf("body = %s, want %s", rec.Body, tc.want)
			}
		})
	}
}

func ticketThreadType() conversations.ThreadType    { return conversations.ThreadChat }
func assistantThreadType() conversations.ThreadType { return conversations.ThreadAssistant }

func TestWriteForkSessionError(t *testing.T) {
	cases := map[error]int{
		rewindsession.ErrTurnNotFinished:  http.StatusNotFound,
		rewindsession.ErrTurnNotInLineage: http.StatusNotFound,
		ticket.ErrBusy:                    http.StatusConflict,
		errors.New("database down"):       http.StatusInternalServerError,
	}
	for err, code := range cases {
		rec := httptest.NewRecorder()
		writeForkSessionError(rec, err)
		if rec.Code != code {
			t.Errorf("%v: code = %d, want %d", err, rec.Code, code)
		}
	}
}
