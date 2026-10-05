package threadsv2

import (
	"errors"
	"net/http"
	"testing"

	"naokiagents/services/conversations"
)

// A member who may not list the organization's members still sees who wrote
// in the thread (e2e E8: sakai got 403 on /v1/organizations/members and saw
// osaka as "User").
func TestListMessages_NamesTheHumanAuthorsOfThePage(t *testing.T) {
	e := newEnv(conversations.ThreadDiscussion).allowAll()
	e.enforcer.allow[projectID+":tickets:read"] = true
	other := "a-2"
	e.accounts.emails = map[string]string{accountID: "osaka@example.com", other: "sakai@example.com", "a-3": "nobody@example.com"}
	user := func(acct string) {
		e.conv.add(conversations.Message{Type: conversations.TypeUser, AccountID: strp(acct), Payload: payload(t, conversations.UserView{Text: "hi"}, nil)})
	}
	user(accountID)
	user(other)
	user(accountID)
	e.conv.add(conversations.Message{Type: conversations.TypeAssistant, Payload: payload(t, conversations.AssistantView{Text: "a"}, nil)})

	rec, out := e.messages(t, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d, body %s", rec.Code, rec.Body)
	}
	if len(e.accounts.asked) != 2 {
		t.Fatalf("asked for %v, want the two distinct human authors only", e.accounts.asked)
	}
	want := map[string]AuthorInfoDTO{accountID: {Email: "osaka@example.com"}, other: {Email: "sakai@example.com"}}
	if len(out.Authors) != len(want) || out.Authors[accountID] != want[accountID] || out.Authors[other] != want[other] {
		t.Fatalf("authors = %+v, want %+v (never someone who did not write here)", out.Authors, want)
	}
}

func TestListMessages_AuthorLookupFailureKeepsTheTranscript(t *testing.T) {
	e := newEnv(conversations.ThreadChat).allowAll()
	e.conv.add(conversations.Message{Type: conversations.TypeUser, AccountID: strp(accountID), Payload: payload(t, conversations.UserView{Text: "hi"}, nil)})
	e.accounts.err = errors.New("db down")
	rec, out := e.messages(t, "")
	if rec.Code != http.StatusOK || len(out.Messages) != 1 || out.Authors != nil {
		t.Fatalf("code = %d, out = %+v; want the page without authors", rec.Code, out)
	}
}
