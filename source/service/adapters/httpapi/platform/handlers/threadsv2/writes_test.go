package threadsv2

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"naokiagents/services/conversations"
)

// These tests stop at the handler's own decisions. Dispatch to the turn use
// cases needs their DI registrations, which these scopes leave out on purpose:
// a request that gets that far answers 500 here, after every write the
// handler itself makes.

const clientID = "0190a000-0000-7000-8000-0000000000c1"

func (e *env) post(path, body, accept string) *httptest.ResponseRecorder {
	req := e.requestWith(http.MethodPost, path, body)
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	rec := httptest.NewRecorder()
	switch {
	case strings.HasSuffix(path, "/interrupt"):
		e.handler.Interrupt(rec, req)
	default:
		e.handler.SendMessage(rec, req)
	}
	return rec
}

func (e *env) events(kind conversations.EventKind) []conversations.Message {
	var out []conversations.Message
	for _, row := range e.conv.rows {
		var view conversations.EventView
		if row.Type == conversations.TypeEvent && row.Payload.DecodeView(&view) == nil && view.Kind == kind {
			out = append(out, row)
		}
	}
	return out
}

const messagesPath = "/v2/threads/" + threadID + "/messages"

func TestSend_RejectsBeforeWriting(t *testing.T) {
	cases := []struct {
		name   string
		typ    conversations.ThreadType
		body   string
		accept string
		code   int
	}{
		{"client id is not a uuid", conversations.ThreadChat, `{"clientMessageId":"nope","text":"hi"}`, "", http.StatusBadRequest},
		{"unknown mode", conversations.ThreadChat, `{"clientMessageId":"` + clientID + `","text":"hi","mode":"yolo"}`, "", http.StatusUnprocessableEntity},
		{"assistant without a stream", conversations.ThreadAssistant, `{"clientMessageId":"` + clientID + `","text":"hi","mode":"plan"}`, "application/json", http.StatusBadRequest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(c.typ).allowAll()
			rec := e.post(messagesPath, c.body, c.accept)
			if rec.Code != c.code {
				t.Fatalf("code = %d, want %d; body %s", rec.Code, c.code, rec.Body)
			}
			if len(e.conv.rows) != 0 {
				t.Fatalf("rows = %+v, want nothing written", e.conv.rows)
			}
		})
	}
}

// A retry must not run the turn again: the server already has the message.
func TestSend_RetryAnswersThePriorMessageWithoutATurn(t *testing.T) {
	for _, accept := range []string{"", "text/event-stream"} {
		e := newEnv(conversations.ThreadChat).allowAll()
		e.conv.add(conversations.Message{ID: clientID, Type: conversations.TypeUser, AccountID: strp(accountID),
			Payload: payload(t, conversations.UserView{Text: "hi"}, nil)})

		rec := e.post(messagesPath, `{"clientMessageId":"`+clientID+`","text":"hi","mode":"plan"}`, accept)
		if rec.Code != http.StatusOK {
			t.Fatalf("accept %q: code = %d, body %s", accept, rec.Code, rec.Body)
		}
		var out acceptedResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.MessageID != clientID || out.TurnID != clientID {
			t.Fatalf("accept %q: body = %s (%v), want the prior message as its own turn", accept, rec.Body, err)
		}
		if len(e.conv.rows) != 1 {
			t.Fatalf("accept %q: rows = %d, want no new rows (not even the mode)", accept, len(e.conv.rows))
		}
	}
}

func TestSend_WritesTheModeOnlyWhenItChanges(t *testing.T) {
	cases := []struct {
		current, requested string
		written            int
	}{
		{"", "plan", 1},
		{"plan", "plan", 0},
		{"", "default", 0},
		{"plan", "default", 1},
	}
	for _, c := range cases {
		e := newEnv(conversations.ThreadChat).allowAll()
		e.conv.state = conversations.ThreadState{Mode: c.current}
		e.post(messagesPath, `{"clientMessageId":"`+clientID+`","text":"hi","mode":"`+c.requested+`"}`, "")
		got := e.events(conversations.EventModeChanged)
		if len(got) != c.written {
			t.Fatalf("%q → %q: %d mode_changed events, want %d", c.current, c.requested, len(got), c.written)
		}
		if c.written == 1 {
			var view conversations.EventView
			if err := got[0].Payload.DecodeView(&view); err != nil || view.Mode != c.requested {
				t.Fatalf("%q → %q: event view = %+v, %v", c.current, c.requested, view, err)
			}
		}
	}
}

func TestInterrupt_WritesARequestOnlyForARunningTurn(t *testing.T) {
	path := "/v2/threads/" + threadID + "/interrupt"

	idle := newEnv(conversations.ThreadAssistant).allowAll()
	idle.conv.state = conversations.ThreadState{OpenTurnID: "u-1"} // current, but ended
	if rec := idle.post(path, "", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("idle: code = %d, body %s", rec.Code, rec.Body)
	}
	if n := len(idle.events(conversations.EventInterruptRequested)); n != 0 {
		t.Fatalf("idle: %d interrupt events, want 0", n)
	}

	busy := newEnv(conversations.ThreadAssistant).allowAll()
	busy.conv.state = conversations.ThreadState{OpenTurnID: "u-1", RunningTurnID: "u-1"}
	if rec := busy.post(path, "", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("busy: code = %d, body %s", rec.Code, rec.Body)
	}
	got := busy.events(conversations.EventInterruptRequested)
	if len(got) != 1 || got[0].TurnID == nil || *got[0].TurnID != "u-1" {
		t.Fatalf("busy: interrupt events = %+v, want one for turn u-1", got)
	}
}

func TestGetThread_ExposesTheRunningTurn(t *testing.T) {
	e := newEnv(conversations.ThreadChat).allowAll()
	e.conv.state = conversations.ThreadState{OpenTurnID: "u-1", RunningTurnID: "u-1"}
	rec, out := e.thread(t)
	if rec.Code != http.StatusOK || out.State.RunningTurnID != "u-1" || !strings.Contains(rec.Body.String(), `"runningTurnId":"u-1"`) {
		t.Fatalf("code = %d, state = %+v, body %s", rec.Code, out.State, rec.Body)
	}
}
