package threadsv2

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"naokiagents/services/conversations"
)

const versionMarksPath = "/v2/threads/" + threadID + "/version-marks"

func (e *env) getVersionMarks() *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.handler.ListVersionMarks(rec, e.request(versionMarksPath))
	return rec
}

func (e *env) putVersionMark(turn, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := e.requestWith(http.MethodPut, versionMarksPath+"/"+turn, body)
	req.SetPathValue("turnId", turn)
	e.handler.SetVersionMark(rec, req)
	return rec
}

func finishedTurn(t *testing.T, e *env) string {
	t.Helper()
	turn := e.conv.add(conversations.Message{ID: turnID, Type: conversations.TypeUser, AccountID: strp(accountID), Payload: payload(t, conversations.UserView{Text: "one"}, nil)})
	e.conv.add(conversations.Message{Type: conversations.TypeEvent, TurnID: &turn.ID, Payload: payload(t, conversations.EventView{Kind: conversations.EventTurnEnded, Status: conversations.TurnCompleted}, nil)})
	return turn.ID
}

func TestVersionMarks_AuthAndSessionThread(t *testing.T) {
	denied := newEnv(conversations.ThreadChat).session(false, nil)
	if rec := denied.getVersionMarks(); rec.Code != http.StatusForbidden {
		t.Fatalf("read auth code = %d, body %s", rec.Code, rec.Body)
	}
	if rec := denied.putVersionMark(turnID, `{"name":null,"favorite":false}`); rec.Code != http.StatusForbidden {
		t.Fatalf("write auth code = %d, body %s", rec.Code, rec.Body)
	}
	nonSession := newEnv(conversations.ThreadDiscussion).allowAll().session(false, nil)
	if rec := nonSession.getVersionMarks(); rec.Code != http.StatusNotFound {
		t.Fatalf("non-session code = %d, body %s", rec.Code, rec.Body)
	}
}

func TestVersionMarks_SetGetAndDelete(t *testing.T) {
	e := newEnv(conversations.ThreadChat).allowAll().session(false, nil)
	turn := finishedTurn(t, e)
	if rec := e.putVersionMark(turn, `{"name":"  release candidate  ","favorite":true}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"release candidate"`) {
		t.Fatalf("upsert = %d, body %s", rec.Code, rec.Body)
	}
	if rec := e.getVersionMarks(); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"turnId":"`+turn+`"`) || !strings.Contains(rec.Body.String(), `"favorite":true`) {
		t.Fatalf("get = %d, body %s", rec.Code, rec.Body)
	}
	if rec := e.putVersionMark(turn, `{"name":" ","favorite":false}`); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"turnId":"`+turn+`","name":null,"favorite":false,"updatedAt":null}` {
		t.Fatalf("delete = %d, body %s", rec.Code, rec.Body)
	}
	if rec := e.getVersionMarks(); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"marks":[]}` {
		t.Fatalf("get after delete = %d, body %s", rec.Code, rec.Body)
	}
}

func TestVersionMarks_InvalidTurnAndLongName(t *testing.T) {
	e := newEnv(conversations.ThreadChat).allowAll().session(false, nil)
	unknown := "0190a000-0000-7000-8000-0000000000ef"
	if rec := e.putVersionMark(unknown, `{"name":"saved","favorite":false}`); rec.Code != http.StatusNotFound || strings.TrimSpace(rec.Body.String()) != `{"error":"turn not found"}` {
		t.Fatalf("unknown = %d, body %s", rec.Code, rec.Body)
	}
	open := e.conv.add(conversations.Message{ID: turnID, Type: conversations.TypeUser, AccountID: strp(accountID), Payload: payload(t, conversations.UserView{Text: "open"}, nil)})
	if rec := e.putVersionMark(open.ID, `{"name":"saved","favorite":false}`); rec.Code != http.StatusNotFound {
		t.Fatalf("unfinished = %d, body %s", rec.Code, rec.Body)
	}
	long := strings.Repeat("é", 81)
	if rec := e.putVersionMark(open.ID, fmt.Sprintf(`{"name":%q,"favorite":false}`, long)); rec.Code != http.StatusBadRequest || strings.TrimSpace(rec.Body.String()) != `{"error":"name must be at most 80 characters"}` {
		t.Fatalf("long = %d, body %s", rec.Code, rec.Body)
	}
}
