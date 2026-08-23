//go:build integration

package sessions

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"naokiagents/service/presentation/service/e2e/internal/httpclient"
	"naokiagents/service/presentation/service/e2e/internal/integration"
)

type sessionDTO struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Status       string `json:"status"`
	SubStatus    string `json:"subStatus"`
	Kind         string `json:"kind"`
	ChatThreadID string `json:"chatThreadId"`
}

func createProject(t *testing.T, baseURL, token, orgID string) string {
	t.Helper()
	deps := integration.Dependencies(t)
	projectName := fmt.Sprintf("sess-proj-%d", time.Now().UnixNano())
	body := fmt.Sprintf(`{"name":%q}`, projectName)
	res := httpclient.JSONRequest(t, http.MethodPost, baseURL+"/v1/projects", strings.NewReader(body), token, orgID)
	b := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create project: %d %s", res.StatusCode, b)
	}
	return integration.ProjectIDByOrganizationAndName(t, deps.DB, orgID, projectName)
}

// L1: create, list, get, list messages, transition; L4: send without Accept.
func TestHTTPAPI_Sessions_L1_CreateListGetMessagesTransition(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("sess-%d", time.Now().UnixNano()))
	projectID := createProject(t, srv.URL, sess.AccessToken, orgID)

	resCreate := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects/"+projectID+"/sessions", strings.NewReader("{}"), sess.AccessToken, orgID)
	bodyCreate := httpclient.ReadBody(t, resCreate)
	if resCreate.StatusCode != http.StatusCreated {
		t.Fatalf("POST sessions status = %d, body = %s", resCreate.StatusCode, bodyCreate)
	}
	created := httpclient.DecodeJSON[sessionDTO](t, bodyCreate)
	if created.ID == "" || created.Kind != "INTERACTIVE" || created.Status != "IN_PROGRESS" {
		t.Fatalf("create response = %+v, want id, kind INTERACTIVE, status IN_PROGRESS", created)
	}
	if created.ChatThreadID == "" {
		t.Fatalf("create missing chatThreadId: %+v", created)
	}
	sessionID := created.ID

	resList := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+projectID+"/sessions?offset=0&limit=50", nil, sess.AccessToken, orgID)
	bodyList := httpclient.ReadBody(t, resList)
	if resList.StatusCode != http.StatusOK {
		t.Fatalf("GET sessions list status = %d, body = %s", resList.StatusCode, bodyList)
	}
	list := httpclient.DecodeJSON[struct {
		Items []sessionDTO `json:"items"`
		Total int          `json:"total"`
	}](t, bodyList)
	found := false
	for _, it := range list.Items {
		if it.ID == sessionID && it.Kind == "INTERACTIVE" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("list sessions missing created id: %+v", list)
	}

	resGet := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/sessions/"+sessionID, nil, sess.AccessToken, orgID)
	bodyGet := httpclient.ReadBody(t, resGet)
	if resGet.StatusCode != http.StatusOK {
		t.Fatalf("GET session status = %d, body = %s", resGet.StatusCode, bodyGet)
	}
	got := httpclient.DecodeJSON[sessionDTO](t, bodyGet)
	if got.ID != sessionID || got.Status != "IN_PROGRESS" || got.Kind != "INTERACTIVE" {
		t.Fatalf("get session = %+v", got)
	}

	resMsgs := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/sessions/"+sessionID+"/messages?offset=0&limit=50", nil, sess.AccessToken, orgID)
	bodyMsgs := httpclient.ReadBody(t, resMsgs)
	if resMsgs.StatusCode != http.StatusOK {
		t.Fatalf("GET session messages status = %d, body = %s", resMsgs.StatusCode, bodyMsgs)
	}
	msgs := httpclient.DecodeJSON[struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
		Total int `json:"total"`
	}](t, bodyMsgs)
	if msgs.Total != 0 || len(msgs.Items) != 0 {
		t.Fatalf("expected empty messages on new session, got %+v", msgs)
	}

	// Transition while idle (send lease would block CANCELLED/DONE).
	transBody := `{"status":"CANCELLED"}`
	resTrans := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/sessions/"+sessionID+"/transition", strings.NewReader(transBody), sess.AccessToken, orgID)
	bodyTrans := httpclient.ReadBody(t, resTrans)
	if resTrans.StatusCode != http.StatusOK {
		t.Fatalf("POST session transition status = %d, body = %s", resTrans.StatusCode, bodyTrans)
	}
	trans := httpclient.DecodeJSON[struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}](t, bodyTrans)
	if trans.ID != sessionID || trans.Status != "CANCELLED" {
		t.Fatalf("transition response = %+v, want CANCELLED", trans)
	}

	// Non-SSE clients get 202 and the turn runs detached (workbench / fire-and-forget).
	resCreate2 := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects/"+projectID+"/sessions", strings.NewReader("{}"), sess.AccessToken, orgID)
	bodyCreate2 := httpclient.ReadBody(t, resCreate2)
	if resCreate2.StatusCode != http.StatusCreated {
		t.Fatalf("POST sessions (2) status = %d, body = %s", resCreate2.StatusCode, bodyCreate2)
	}
	created2 := httpclient.DecodeJSON[sessionDTO](t, bodyCreate2)
	resSendNoAccept := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/sessions/"+created2.ID+"/messages", strings.NewReader(`{"content":"hi"}`), sess.AccessToken, orgID)
	bodySend := httpclient.ReadBody(t, resSendNoAccept)
	if resSendNoAccept.StatusCode != http.StatusAccepted {
		t.Fatalf("POST messages without Accept status = %d, want 202, body = %s", resSendNoAccept.StatusCode, bodySend)
	}
	ack := httpclient.DecodeJSON[struct {
		Accepted       bool `json:"accepted"`
		SendInProgress bool `json:"sendInProgress"`
	}](t, bodySend)
	if !ack.Accepted || !ack.SendInProgress {
		t.Fatalf("POST messages ack = %+v", ack)
	}
}
