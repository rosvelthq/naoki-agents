package threadsv2

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"naokiagents/services/conversations"
)

func seed(t *testing.T, e *env, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		e.conv.add(conversations.Message{Type: conversations.TypeUser, AccountID: strp(accountID),
			Payload: payload(t, conversations.UserView{Text: "hi"}, nil)})
	}
}

func positions(msgs []MessageDTO) (first, last int64, n int) {
	if len(msgs) == 0 {
		return 0, 0, 0
	}
	return msgs[0].Position, msgs[len(msgs)-1].Position, len(msgs)
}

func TestListMessages_Pagination(t *testing.T) {
	e := newEnv(conversations.ThreadDiscussion).allowAll()
	seed(t, e, 120)

	cases := []struct {
		name        string
		query       string
		first, last int64
		n           int
		hasMore     bool
	}{
		{"newest default limit", "", 71, 120, 50, true},
		{"newest custom limit", "?limit=10", 111, 120, 10, true},
		{"before", "?limit=10&before=50", 40, 49, 10, true},
		{"before reaches the start", "?limit=10&before=5", 1, 4, 4, false},
		{"after", "?limit=5&after=110", 111, 115, 5, true},
		{"after reaches the end", "?limit=5&after=115", 116, 120, 5, false},
		{"after past the end", "?after=120", 0, 0, 0, false},
		{"limit capped at 200", "?limit=500", 1, 120, 120, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec, out := e.messages(t, c.query)
			if rec.Code != http.StatusOK {
				t.Fatalf("code = %d, body %s", rec.Code, rec.Body)
			}
			first, last, n := positions(out.Messages)
			if first != c.first || last != c.last || n != c.n || out.HasMore != c.hasMore {
				t.Fatalf("got [%d..%d] n=%d hasMore=%v, want [%d..%d] n=%d hasMore=%v",
					first, last, n, out.HasMore, c.first, c.last, c.n, c.hasMore)
			}
			for i := 1; i < len(out.Messages); i++ {
				if out.Messages[i].Position <= out.Messages[i-1].Position {
					t.Fatalf("page not ascending at %d", i)
				}
			}
		})
	}

	// The cap is what reaches the service, not just what is returned.
	e.messages(t, "?limit=500")
	if e.conv.lastTail.MaxRows != maxLimit+1 {
		t.Fatalf("Tail.MaxRows = %d, want %d", e.conv.lastTail.MaxRows, maxLimit+1)
	}
	e.messages(t, "?after=3&limit=500")
	if e.conv.lastList.Limit != maxLimit || e.conv.lastList.AfterPosition != 3 {
		t.Fatalf("List = %+v, want limit %d after 3", e.conv.lastList, maxLimit)
	}
}

func TestListMessages_EmptyThreadIsAnEmptyArray(t *testing.T) {
	e := newEnv(conversations.ThreadDiscussion).allowAll()
	rec, _ := e.messages(t, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"messages":[]`) {
		t.Fatalf("code = %d, body %s", rec.Code, rec.Body)
	}
}

func TestListMessages_BadQueryIs400(t *testing.T) {
	e := newEnv(conversations.ThreadDiscussion).allowAll()
	for _, q := range []string{"?before=5&after=2", "?limit=0", "?limit=-3", "?limit=abc", "?before=0", "?after=-1", "?before=x"} {
		if rec, _ := e.messages(t, q); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: code = %d, want 400", q, rec.Code)
		}
	}
}

// The DTO carries the human view only. The secret below lives in the provider
// part of every row; it must not appear anywhere in the response.
func TestListMessages_DTOShape(t *testing.T) {
	const secret = "SECRET-PROVIDER-CONTENT"
	e := newEnv(conversations.ThreadChat).allowAll()
	user := e.conv.add(conversations.Message{Type: conversations.TypeUser, AccountID: strp("a-9"),
		Payload: payload(t, conversations.UserView{Text: "hello"}, nil)})
	asst := e.conv.add(conversations.Message{Type: conversations.TypeAssistant, AgentID: strp("ag-1"), TurnID: &user.ID,
		Payload: payload(t,
			conversations.AssistantView{Text: "working", Calls: []conversations.CallView{{ID: "c1", Name: "run", Preview: "runs tests"}}},
			conversations.AssistantLLM{Reasoning: secret, Calls: []conversations.CallLLM{{ID: "c1", Arguments: json.RawMessage(`{"cmd":"` + secret + `"}`)}}})})
	platform := e.conv.add(conversations.Message{Type: conversations.TypeAssistant, TurnID: &user.ID,
		Payload: payload(t, conversations.AssistantView{Text: "naoki"}, nil)})
	failed := e.conv.add(conversations.Message{Type: conversations.TypeToolResult, ToolCallID: strp("c1"), TurnID: &user.ID,
		Payload: payload(t, conversations.ToolResultView{Preview: "1 failed", Error: "exit 1", Card: json.RawMessage(`{"kind":"plan","steps":2}`)},
			conversations.ToolResultLLM{Output: secret})})
	ok := e.conv.add(conversations.Message{Type: conversations.TypeToolResult, ToolCallID: strp("c2"),
		Payload: payload(t, conversations.ToolResultView{Preview: "done"}, conversations.ToolResultLLM{Output: secret})})
	answered := e.conv.add(conversations.Message{Type: conversations.TypeToolResult, ToolCallID: strp("c3"), AccountID: strp("a-9"),
		Payload: payload(t, conversations.ToolResultView{Preview: "yes", AnsweredBy: "a-9"}, nil)})
	event := e.conv.add(conversations.Message{Type: conversations.TypeEvent, TurnID: &user.ID,
		Payload: payload(t, conversations.EventView{Kind: conversations.EventTurnEnded, Status: conversations.TurnCompleted,
			HeadSHA: "902c910bfeb553777a4a98bb19ac7368c323de65", Branch: "naoki/exec/t1/1"}, nil)})

	rec, out := e.messages(t, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d, body %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	if strings.Contains(body, secret) {
		t.Fatalf("provider content leaked: %s", body)
	}
	var raw struct {
		Messages []map[string]json.RawMessage `json:"messages"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for _, m := range raw.Messages {
		if _, has := m["llm"]; has {
			t.Fatalf("message exposes llm: %s", body)
		}
		if _, has := m["payload"]; has {
			t.Fatalf("message exposes payload: %s", body)
		}
	}

	byID := map[string]MessageDTO{}
	for _, m := range out.Messages {
		byID[m.ID] = m
	}
	author := func(id string) string {
		a := byID[id].Author
		if a.ID == nil {
			return a.Kind
		}
		return a.Kind + ":" + *a.ID
	}
	for id, want := range map[string]string{
		user.ID: "user:a-9", asst.ID: "agent:ag-1", platform.ID: "agent", failed.ID: "system",
		ok.ID: "system", answered.ID: "user:a-9", event.ID: "system",
	} {
		if got := author(id); got != want {
			t.Errorf("author(%s) = %q, want %q", byID[id].Type, got, want)
		}
	}
	for id, want := range map[string]string{failed.ID: "error", ok.ID: "ok", answered.ID: "ok", user.ID: "", asst.ID: "", event.ID: ""} {
		if got := byID[id].Status; got != want {
			t.Errorf("status(%s) = %q, want %q", byID[id].Type, got, want)
		}
	}

	f := byID[failed.ID]
	if f.ToolCallID == nil || *f.ToolCallID != "c1" || f.TurnID == nil || *f.TurnID != user.ID || f.PublishedAt == nil || f.Position != 4 {
		t.Fatalf("tool result fields = %+v", f)
	}
	var view conversations.ToolResultView
	if err := json.Unmarshal(f.View, &view); err != nil || string(view.Card) != `{"kind":"plan","steps":2}` || view.Error != "exit 1" {
		t.Fatalf("view = %s (%v), want the card as stored", f.View, err)
	}
	var av conversations.AssistantView
	if err := json.Unmarshal(byID[asst.ID].View, &av); err != nil || len(av.Calls) != 1 || av.Calls[0].Preview != "runs tests" {
		t.Fatalf("assistant view = %s", byID[asst.ID].View)
	}
	// The commit a turn ended on reaches the app as view.headSha/view.branch,
	// the point "undo to before the next message" restores.
	var ended struct {
		Kind    string `json:"kind"`
		HeadSHA string `json:"headSha"`
		Branch  string `json:"branch"`
	}
	if err := json.Unmarshal(byID[event.ID].View, &ended); err != nil || ended.Kind != "turn_ended" ||
		ended.HeadSHA != "902c910bfeb553777a4a98bb19ac7368c323de65" || ended.Branch != "naoki/exec/t1/1" {
		t.Fatalf("turn_ended view = %s (%v)", byID[event.ID].View, err)
	}
}

func TestListMessages_RedactedRow(t *testing.T) {
	e := newEnv(conversations.ThreadDiscussion).allowAll()
	m := e.conv.add(conversations.Message{Type: conversations.TypeToolResult, ToolCallID: strp("c1"),
		Payload: payload(t, conversations.ToolResultView{Preview: "kept"}, nil)})
	e.conv.rows[0].RedactedAt = m.PublishedAt
	_, out := e.messages(t, "")
	if len(out.Messages) != 1 || !out.Messages[0].Redacted {
		t.Fatalf("messages = %+v, want one redacted row", out.Messages)
	}
}

func ask(t *testing.T, e *env, callID string, interactive bool) conversations.Message {
	t.Helper()
	call := conversations.CallView{ID: callID, Name: "naoki_ask_user", Preview: "asks"}
	if interactive {
		call.Interaction = &conversations.Interaction{Kind: "choice", Question: "Which?", Options: []string{"a", "b"}}
	} else {
		call.Name = "run"
	}
	return e.conv.add(conversations.Message{Type: conversations.TypeAssistant,
		Payload: payload(t, conversations.AssistantView{Calls: []conversations.CallView{call}}, nil)})
}

func result(t *testing.T, e *env, callID string) {
	t.Helper()
	e.conv.add(conversations.Message{Type: conversations.TypeToolResult, ToolCallID: strp(callID), AccountID: strp(accountID),
		Payload: payload(t, conversations.ToolResultView{Preview: "a", AnsweredBy: accountID}, nil)})
}

func TestGetThread_StateAndPendingAsk(t *testing.T) {
	t.Run("unanswered ask", func(t *testing.T) {
		e := newEnv(conversations.ThreadChat).allowAll()
		e.conv.state = conversations.ThreadState{Mode: "plan", AgentID: "ag-2", OpenTurnID: "u-1"}
		seed(t, e, 3)
		m := ask(t, e, "c1", true)
		rec, out := e.thread(t)
		if rec.Code != http.StatusOK {
			t.Fatalf("code = %d, body %s", rec.Code, rec.Body)
		}
		if out.Thread.ID != threadID || out.Thread.Type != "CHAT" || out.Thread.TicketID == nil || *out.Thread.TicketID != ticketID {
			t.Fatalf("thread = %+v", out.Thread)
		}
		if out.State.Mode != "plan" || out.State.AgentID != "ag-2" {
			t.Fatalf("state = %+v", out.State)
		}
		if out.PendingAsk == nil || out.PendingAsk.MessageID != m.ID || out.PendingAsk.CallID != "c1" ||
			out.PendingAsk.Interaction == nil || out.PendingAsk.Interaction.Question != "Which?" {
			t.Fatalf("pendingAsk = %+v, want %s/c1", out.PendingAsk, m.ID)
		}
	})
	t.Run("answered ask", func(t *testing.T) {
		e := newEnv(conversations.ThreadChat).allowAll()
		ask(t, e, "c1", true)
		result(t, e, "c1")
		seed(t, e, 2)
		rec, out := e.thread(t)
		if rec.Code != http.StatusOK || out.PendingAsk != nil {
			t.Fatalf("code = %d, pendingAsk = %+v, want none", rec.Code, out.PendingAsk)
		}
		if strings.Contains(rec.Body.String(), "pendingAsk") {
			t.Fatalf("pendingAsk should be omitted: %s", rec.Body)
		}
	})
	t.Run("a reused call id answers the nearest call, not the ask", func(t *testing.T) {
		e := newEnv(conversations.ThreadChat).allowAll()
		m := ask(t, e, "call_0", true)
		ask(t, e, "call_0", false) // a later, non-interactive call with the same id
		result(t, e, "call_0")     // answers the later call
		_, out := e.thread(t)
		if out.PendingAsk == nil || out.PendingAsk.MessageID != m.ID {
			t.Fatalf("pendingAsk = %+v, want the ask %s", out.PendingAsk, m.ID)
		}
	})
	t.Run("a newer ask supersedes an older one", func(t *testing.T) {
		e := newEnv(conversations.ThreadChat).allowAll()
		ask(t, e, "c1", true)
		ask(t, e, "c2", true)
		result(t, e, "c2")
		_, out := e.thread(t)
		if out.PendingAsk != nil {
			t.Fatalf("pendingAsk = %+v, want none (the newest ask is answered)", out.PendingAsk)
		}
	})
	t.Run("an ask older than one page is still found", func(t *testing.T) {
		e := newEnv(conversations.ThreadChat).allowAll()
		m := ask(t, e, "c1", true)
		seed(t, e, pendingAskPage+10)
		_, out := e.thread(t)
		if out.PendingAsk == nil || out.PendingAsk.MessageID != m.ID {
			t.Fatalf("pendingAsk = %+v, want %s", out.PendingAsk, m.ID)
		}
	})
}

// Each thread type is read with exactly the permission of its old route.
func TestAuthorization_PerThreadType(t *testing.T) {
	cases := []struct {
		name  string
		typ   conversations.ThreadType
		grant string // the permission the old route checks
	}{
		{"assistant", conversations.ThreadAssistant, orgID + ":chat:use"},
		{"chat (session)", conversations.ThreadChat, orgID + ":session:use"},
		{"discussion", conversations.ThreadDiscussion, projectID + ":tickets:read"},
		{"system", conversations.ThreadSystem, projectID + ":tickets:read"},
	}
	for _, c := range cases {
		t.Run(c.name+" allowed", func(t *testing.T) {
			e := newEnv(c.typ)
			e.enforcer.allow[c.grant] = true
			seed(t, e, 1)
			if rec, _ := e.messages(t, ""); rec.Code != http.StatusOK {
				t.Fatalf("messages code = %d, body %s", rec.Code, rec.Body)
			}
			if rec, _ := e.thread(t); rec.Code != http.StatusOK {
				t.Fatalf("thread code = %d, body %s", rec.Code, rec.Body)
			}
			for _, k := range e.enforcer.checks {
				if k != c.grant {
					t.Fatalf("checked %q, want only %q", k, c.grant)
				}
			}
		})
		t.Run(c.name+" denied", func(t *testing.T) {
			e := newEnv(c.typ).allowAll()
			delete(e.enforcer.allow, c.grant)
			if rec, _ := e.messages(t, ""); rec.Code != http.StatusForbidden {
				t.Fatalf("messages code = %d, want 403", rec.Code)
			}
			if rec, _ := e.thread(t); rec.Code != http.StatusForbidden {
				t.Fatalf("thread code = %d, want 403", rec.Code)
			}
		})
	}
}

func TestAuthorization_AssistantOwnerOnly(t *testing.T) {
	e := newEnv(conversations.ThreadAssistant).allowAll()
	e.conv.thread.CreatedBy = strp("someone-else")
	if rec, _ := e.messages(t, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("code = %d, want 404 (like GET /v1/assistant/threads/{id})", rec.Code)
	}
}

func TestAuthorization_TicketThreadsNeedTheirTicket(t *testing.T) {
	for _, typ := range []conversations.ThreadType{conversations.ThreadChat, conversations.ThreadDiscussion, conversations.ThreadSystem} {
		e := newEnv(typ).allowAll()
		delete(e.tickets.tickets, ticketID)
		if rec, _ := e.messages(t, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s without ticket: code = %d, want 404", typ, rec.Code)
		}
		e = newEnv(typ).allowAll()
		e.conv.thread.TicketID = nil
		if rec, _ := e.messages(t, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s with no ticket id: code = %d, want 404", typ, rec.Code)
		}
	}
}

func TestAuthorization_OtherOrganizationIs404(t *testing.T) {
	e := newEnv(conversations.ThreadDiscussion).allowAll()
	e.conv.thread.OrganizationID = "o-other"
	if rec, _ := e.messages(t, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("messages code = %d, want 404", rec.Code)
	}
	if rec, _ := e.thread(t); rec.Code != http.StatusNotFound {
		t.Fatalf("thread code = %d, want 404", rec.Code)
	}
	if len(e.enforcer.checks) != 0 {
		t.Fatalf("permissions checked for a foreign thread: %v", e.enforcer.checks)
	}
}

func TestAuthorization_MalformedIDIs404(t *testing.T) {
	e := newEnv(conversations.ThreadDiscussion).allowAll()
	req := e.request("/v2/threads/nope/messages")
	req.SetPathValue("threadId", "nope")
	rec := newRecorder()
	e.handler.ListMessages(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("code = %d, want 404", rec.Code)
	}
}

func TestClientVersionIsLogged(t *testing.T) {
	e := newEnv(conversations.ThreadDiscussion).allowAll()
	req := e.request("/v2/threads/" + threadID + "/messages")
	req.Header.Set(ClientVersionHeader, "naoki-app/1.4.2")
	e.handler.ListMessages(newRecorder(), req)
	if len(e.logger.entries) != 1 {
		t.Fatalf("log entries = %d, want 1", len(e.logger.entries))
	}
	fields := e.logger.entries[0].Context()["fields"]
	if fields["clientVersion"] != "naoki-app/1.4.2" || fields["threadId"] != threadID {
		t.Fatalf("fields = %v", fields)
	}
}
