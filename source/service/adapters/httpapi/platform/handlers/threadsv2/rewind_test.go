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
	"naokiagents/service/core/application/usecases/testutil"
	rewindsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/rewind"
	versionmarks "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/versionmarks"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/services/conversations"
)

const (
	rewindPath  = "/v2/threads/" + threadID + "/rewind"
	restorePath = "/v2/threads/" + threadID + "/restore"
	rewindSHA   = "902c910bfeb553777a4a98bb19ac7368c323de65"
	forkID      = "0190a000-0000-7000-8000-0000000000f1"
	turnID      = "0190a000-0000-7000-8000-0000000000b1"
)

// ForkThread and UpdateThread complete fakeConversations for the rewind use
// case: the fork is recorded, its history is not modelled here.
func (f *fakeConversations) ForkThread(_ context.Context, cmd conversations.ForkThread) (conversations.Thread, error) {
	parent, at := cmd.ThreadID, cmd.AtPosition
	return conversations.Thread{OrganizationID: orgID, ID: forkID, Type: conversations.ThreadChat, ForkedFromThreadID: &parent, ForkedAtPosition: &at}, nil
}

func (f *fakeConversations) UpdateThread(_ context.Context, cmd conversations.UpdateThread) (conversations.Thread, error) {
	return conversations.Thread{ID: cmd.ThreadID}, nil
}

type stubRestorer struct {
	res interfaces.SessionCodeRestoreResult
}

func (s stubRestorer) RestoreCode(context.Context, interfaces.SessionCodeRestoreRequest) (interfaces.SessionCodeRestoreResult, error) {
	return s.res, nil
}

// session wires the real rewind use case over the env's conversation: the
// thread is the session's chat; busy makes the send lease taken.
func (e *env) session(busy bool, restorer interfaces.SessionCodeRestoreService) *env {
	tickets := &testutil.MockTicketRepository{GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
		return &ticket.Ticket{ID: id, OrganizationID: orgID, Kind: ticket.KindInteractive, Status: ticket.StatusInProgress}, nil
	}}
	state := &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(_ context.Context, id string) (*ticket.SessionState, error) {
			chat := threadID
			return &ticket.SessionState{OrganizationID: orgID, TicketID: id, ChatThreadID: &chat}, nil
		},
		AcquireSendLeaseFn: func(context.Context, string, string, string, time.Duration) (ticket.SessionLeaseAcquireResult, error) {
			if busy {
				return ticket.SessionLeaseBusy, nil
			}
			return ticket.SessionLeaseAcquired, nil
		},
	}
	e.rewind = rewindsession.NewUseCase(tickets, &testutil.MockTicketMemberRepository{}, state, e.conv, restorer, rewindsession.Options{})
	e.versionMarks = versionmarks.NewUseCase(e.rewind, e.conv)
	return e
}

// history writes: my turn (ended on rewindSHA when withHead), then my next
// message, which the tests undo.
func (e *env) history(t *testing.T, withHead bool) (mine, answer conversations.Message) {
	t.Helper()
	first := e.conv.add(conversations.Message{Type: conversations.TypeUser, AccountID: strp(accountID), Payload: payload(t, conversations.UserView{Text: "one"}, nil)})
	ended := conversations.EventView{Kind: conversations.EventTurnEnded, Status: conversations.TurnCompleted}
	if withHead {
		ended.HeadSHA = rewindSHA
	}
	e.conv.add(conversations.Message{Type: conversations.TypeEvent, TurnID: &first.ID, Payload: payload(t, ended, nil)})
	mine = e.conv.add(conversations.Message{ID: "0190a000-0000-7000-8000-0000000000a1", Type: conversations.TypeUser, AccountID: strp(accountID),
		Payload: payload(t, conversations.UserView{Text: "make it blue"}, nil)})
	answer = e.conv.add(conversations.Message{ID: "0190a000-0000-7000-8000-0000000000a2", Type: conversations.TypeAssistant, TurnID: &mine.ID,
		Payload: payload(t, conversations.AssistantView{Text: "done"}, nil)})
	return mine, answer
}

func (e *env) postRewind(body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.handler.Rewind(rec, e.requestWith(http.MethodPost, rewindPath, body))
	return rec
}

func (e *env) postRestore(body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.handler.Restore(rec, e.requestWith(http.MethodPost, restorePath, body))
	return rec
}

func rewindBody(id string) string  { return fmt.Sprintf(`{"messageId":%q}`, id) }
func restoreBody(id string) string { return fmt.Sprintf(`{"turnId":%q}`, id) }

func TestRewind_ReturnsTheContract(t *testing.T) {
	e := newEnv(conversations.ThreadChat).allowAll().session(false, stubRestorer{res: interfaces.SessionCodeRestoreResult{Restored: true}})
	mine, _ := e.history(t, true)
	rec := e.postRewind(rewindBody(mine.ID))
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d, body %s", rec.Code, rec.Body)
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"threadId": forkID, "forkedFromThreadId": threadID, "forkedAtPosition": float64(2),
		"codeRestored": true, "restoredSha": rewindSHA, "codeNote": "", "draftText": "make it blue",
	}
	if len(out) != len(want) {
		t.Fatalf("body = %s, want exactly the contract's fields", rec.Body)
	}
	for k, v := range want {
		if out[k] != v {
			t.Errorf("%s = %#v, want %#v", k, out[k], v)
		}
	}
}

func TestRewind_WithoutCodeRestoredShaIsNull(t *testing.T) {
	e := newEnv(conversations.ThreadChat).allowAll().session(false, stubRestorer{res: interfaces.SessionCodeRestoreResult{Restored: true}})
	mine, _ := e.history(t, false)
	rec := e.postRewind(rewindBody(mine.ID))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"restoredSha":null`) || !strings.Contains(rec.Body.String(), `"codeRestored":false`) {
		t.Fatalf("code = %d, body %s", rec.Code, rec.Body)
	}
	var out RewindResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.CodeNote == "" {
		t.Fatalf("codeNote must say why: %s (%v)", rec.Body, err)
	}
}

func TestRewind_StatusCodes(t *testing.T) {
	cases := []struct {
		name string
		typ  conversations.ThreadType
		busy bool
		body func(mine, answer conversations.Message) string
		code int
		want string
	}{
		{name: "busy", typ: conversations.ThreadChat, busy: true, body: func(m, _ conversations.Message) string { return rewindBody(m.ID) }, code: http.StatusConflict, want: `{"error":"busy"}`},
		{name: "not a user message", typ: conversations.ThreadChat, body: func(_, a conversations.Message) string { return rewindBody(a.ID) }, code: http.StatusUnprocessableEntity},
		{name: "unknown message", typ: conversations.ThreadChat, body: func(_, _ conversations.Message) string { return rewindBody("0190a000-0000-7000-8000-0000000000ff") }, code: http.StatusNotFound},
		{name: "message id not a uuid", typ: conversations.ThreadChat, body: func(_, _ conversations.Message) string { return rewindBody("m-1") }, code: http.StatusNotFound},
		{name: "bad body", typ: conversations.ThreadChat, body: func(_, _ conversations.Message) string { return `{"messageId":1}` }, code: http.StatusBadRequest},
		{name: "unknown field", typ: conversations.ThreadChat, body: func(m, _ conversations.Message) string { return `{"messageId":"` + m.ID + `","x":1}` }, code: http.StatusBadRequest},
		{name: "assistant thread", typ: conversations.ThreadAssistant, body: func(m, _ conversations.Message) string { return rewindBody(m.ID) }, code: http.StatusNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(c.typ).allowAll().session(c.busy, nil)
			mine, answer := e.history(t, true)
			rec := e.postRewind(c.body(mine, answer))
			if rec.Code != c.code {
				t.Fatalf("code = %d, want %d; body %s", rec.Code, c.code, rec.Body)
			}
			if c.want != "" && strings.TrimSpace(rec.Body.String()) != c.want {
				t.Fatalf("body = %s, want %s", rec.Body, c.want)
			}
		})
	}
}

func TestRewind_NeedsTheSessionPermission(t *testing.T) {
	e := newEnv(conversations.ThreadChat).session(false, nil)
	mine, _ := e.history(t, true)
	if rec := e.postRewind(rewindBody(mine.ID)); rec.Code != http.StatusForbidden {
		t.Fatalf("code = %d, body %s", rec.Code, rec.Body)
	}
	if len(e.enforcer.checks) == 0 || e.enforcer.checks[0] != orgID+":session:use" {
		t.Fatalf("checks = %v, want session:use as for sending", e.enforcer.checks)
	}
}

func TestWriteRewindError(t *testing.T) {
	cases := map[error]int{
		fmt.Errorf("x: %w", conversations.ErrNotFound): http.StatusNotFound,
		ticket.ErrNotFound:             http.StatusNotFound,
		ticket.ErrBusy:                 http.StatusConflict,
		ticket.ErrSessionAwaitingUser:  http.StatusConflict,
		ticket.ErrNotUserMessage:       http.StatusUnprocessableEntity,
		ticket.ErrInvalidSession:       http.StatusUnprocessableEntity,
		errors.New("database is down"): http.StatusInternalServerError,
	}
	for err, code := range cases {
		rec := httptest.NewRecorder()
		writeRewindError(rec, err)
		if rec.Code != code {
			t.Errorf("%v: code = %d, want %d", err, rec.Code, code)
		}
		if code == http.StatusConflict && strings.TrimSpace(rec.Body.String()) != `{"error":"busy"}` {
			t.Errorf("%v: body = %s", err, rec.Body)
		}
	}
}

func TestRestore_ReturnsTheRewindContractAtTurnEnd(t *testing.T) {
	e := newEnv(conversations.ThreadChat).allowAll().session(false, stubRestorer{res: interfaces.SessionCodeRestoreResult{Restored: true}})
	turn := e.conv.add(conversations.Message{ID: turnID, Type: conversations.TypeUser, AccountID: strp(accountID), Payload: payload(t, conversations.UserView{Text: "one"}, nil)})
	e.conv.add(conversations.Message{Type: conversations.TypeAssistant, TurnID: &turn.ID, Payload: payload(t, conversations.AssistantView{Text: "done"}, nil)})
	e.conv.add(conversations.Message{Type: conversations.TypeEvent, TurnID: &turn.ID, Payload: payload(t, conversations.EventView{
		Kind: conversations.EventTurnEnded, Status: conversations.TurnCompleted, HeadSHA: rewindSHA, Branch: "naoki/exec/t-1/1",
	}, nil)})
	e.conv.add(conversations.Message{Type: conversations.TypeEvent, TurnID: &turn.ID, Payload: payload(t, conversations.EventView{
		Kind: conversations.EventState, State: &conversations.StateView{Title: "after"},
	}, nil)})

	rec := e.postRestore(restoreBody(turn.ID))
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d, body %s", rec.Code, rec.Body)
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"threadId": forkID, "forkedFromThreadId": threadID, "forkedAtPosition": float64(3),
		"codeRestored": true, "restoredSha": rewindSHA, "codeNote": "", "draftText": "",
	}
	if len(out) != len(want) {
		t.Fatalf("body = %s, want exactly the rewind response fields", rec.Body)
	}
	for k, v := range want {
		if out[k] != v {
			t.Errorf("%s = %#v, want %#v", k, out[k], v)
		}
	}
}

func TestRestore_StatusCodes(t *testing.T) {
	cases := []struct {
		name string
		busy bool
		body string
		code int
		want string
	}{
		{name: "busy unfinished turn", busy: true, body: restoreBody(turnID), code: http.StatusConflict, want: `{"error":"busy"}`},
		{name: "unfinished turn", body: restoreBody(turnID), code: http.StatusBadRequest},
		{name: "unknown turn", body: restoreBody("0190a000-0000-7000-8000-0000000000ff"), code: http.StatusNotFound},
		{name: "turn id not a uuid", body: restoreBody("turn-1"), code: http.StatusNotFound},
		{name: "bad body", body: `{"turnId":1}`, code: http.StatusBadRequest},
		{name: "unknown field", body: `{"turnId":"` + turnID + `","x":1}`, code: http.StatusBadRequest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(conversations.ThreadChat).allowAll().session(c.busy, nil)
			e.conv.add(conversations.Message{ID: turnID, Type: conversations.TypeUser, AccountID: strp(accountID), Payload: payload(t, conversations.UserView{Text: "one"}, nil)})
			rec := e.postRestore(c.body)
			if rec.Code != c.code {
				t.Fatalf("code = %d, want %d; body %s", rec.Code, c.code, rec.Body)
			}
			if c.want != "" && strings.TrimSpace(rec.Body.String()) != c.want {
				t.Fatalf("body = %s, want %s", rec.Body, c.want)
			}
		})
	}
}

func TestRestore_NeedsTheSessionPermission(t *testing.T) {
	e := newEnv(conversations.ThreadChat).session(false, nil)
	if rec := e.postRestore(restoreBody(turnID)); rec.Code != http.StatusForbidden {
		t.Fatalf("code = %d, body %s", rec.Code, rec.Body)
	}
	if len(e.enforcer.checks) == 0 || e.enforcer.checks[0] != orgID+":session:use" {
		t.Fatalf("checks = %v, want session:use as for rewind", e.enforcer.checks)
	}
}

func TestWriteRestoreError(t *testing.T) {
	cases := map[error]int{
		conversations.ErrNotFound:         http.StatusNotFound,
		ticket.ErrNotFound:                http.StatusNotFound,
		ticket.ErrBusy:                    http.StatusConflict,
		rewindsession.ErrTurnNotFinished:  http.StatusBadRequest,
		rewindsession.ErrTurnNotInLineage: http.StatusBadRequest,
		errors.New("database is down"):    http.StatusInternalServerError,
	}
	for err, code := range cases {
		rec := httptest.NewRecorder()
		writeRestoreError(rec, err)
		if rec.Code != code {
			t.Errorf("%v: code = %d, want %d", err, rec.Code, code)
		}
	}
}
