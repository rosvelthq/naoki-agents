//go:build integration

package assistantchat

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

type threadDTO struct {
	ID string `json:"id"`
}

type threadsResponse struct {
	Conversations []threadDTO `json:"conversations"`
}

func newServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(integration.Mux(t))
	t.Cleanup(srv.Close)
	return srv
}

func createThread(t *testing.T, srv *httptest.Server) (token, orgID, threadID string) {
	t.Helper()
	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("assistant-chat-%d", time.Now().UnixNano()))
	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/assistant/threads", strings.NewReader(`{}`), sess.AccessToken, orgID)
	body := httpclient.ReadBody(t, res)
	if res.StatusCode == http.StatusNotFound {
		t.Skip("assistant chat routes are not registered in this environment")
	}
	if res.StatusCode != http.StatusCreated {
		t.Fatalf("create assistant thread: %d %s", res.StatusCode, body)
	}
	threadID = httpclient.DecodeJSON[threadDTO](t, body).ID
	if threadID == "" {
		t.Fatal("create assistant thread response missing id")
	}
	return sess.AccessToken, orgID, threadID
}

func sseRequest(t *testing.T, url, body, token, orgID string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Organization-Id", orgID)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func skipIfRouteUnavailable(t *testing.T, res *http.Response) {
	t.Helper()
	if res.StatusCode == http.StatusNotFound {
		t.Skip("assistant chat routes are not registered in this environment")
	}
}

func TestHTTPAPI_AssistantChat_L1_ThreadLifecycle(t *testing.T) {
	srv := newServer(t)
	token, orgID, threadID := createThread(t, srv)

	resList := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/assistant/threads", nil, token, orgID)
	bodyList := httpclient.ReadBody(t, resList)
	skipIfRouteUnavailable(t, resList)
	if resList.StatusCode != http.StatusOK {
		t.Fatalf("list assistant threads: %d %s", resList.StatusCode, bodyList)
	}
	listed := httpclient.DecodeJSON[threadsResponse](t, bodyList)
	found := false
	for _, thread := range listed.Conversations {
		if thread.ID == threadID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("list assistant threads missing %q: %+v", threadID, listed)
	}

	resGet := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/assistant/threads/"+threadID, nil, token, orgID)
	bodyGet := httpclient.ReadBody(t, resGet)
	skipIfRouteUnavailable(t, resGet)
	if resGet.StatusCode != http.StatusOK {
		t.Fatalf("get assistant thread: %d %s", resGet.StatusCode, bodyGet)
	}
	if got := httpclient.DecodeJSON[threadDTO](t, bodyGet).ID; got != threadID {
		t.Fatalf("get assistant thread id = %q, want %q", got, threadID)
	}
}

func TestHTTPAPI_AssistantChat_L4_SendRequiresSSEAccept(t *testing.T) {
	srv := newServer(t)
	token, orgID, threadID := createThread(t, srv)

	// Unlike interactive-session sends, assistant chat never detaches a turn:
	// clients must explicitly opt into the SSE response before any work starts.
	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/assistant/threads/"+threadID+"/messages", strings.NewReader(`{"content":"hi"}`), token, orgID)
	body := httpclient.ReadBody(t, res)
	skipIfRouteUnavailable(t, res)
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(string(body), "Accept: text/event-stream required") {
		t.Fatalf("send without SSE Accept: %d %s", res.StatusCode, body)
	}
}

func TestHTTPAPI_AssistantChat_L4_SendRejectsBareModelProvider(t *testing.T) {
	srv := newServer(t)
	token, orgID, threadID := createThread(t, srv)

	res := sseRequest(t, srv.URL+"/v1/assistant/threads/"+threadID+"/messages", `{"content":"hi","model":"gemini-3.8-flash"}`, token, orgID)
	body := httpclient.ReadBody(t, res)
	skipIfRouteUnavailable(t, res)
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(string(body), "model provider prefix required") {
		t.Fatalf("send with bare model: %d %s", res.StatusCode, body)
	}
}

func TestHTTPAPI_AssistantChat_L4_SendAllowsPrefixedModel(t *testing.T) {
	deps := integration.Dependencies(t)
	if _, configured := deps.Infra.LLMRegistry.ClientIfConfigured("gemini"); configured {
		t.Skip("Gemini is configured; this contract probe must not call a real LLM provider")
	}

	srv := newServer(t)
	token, orgID, threadID := createThread(t, srv)
	res := sseRequest(t, srv.URL+"/v1/assistant/threads/"+threadID+"/messages", `{"content":"hi","model":"gemini/gemini-3.8-flash"}`, token, orgID)
	body := httpclient.ReadBody(t, res)
	skipIfRouteUnavailable(t, res)
	if strings.Contains(string(body), "model provider prefix required") {
		t.Fatalf("prefixed model rejected as unprefixed: %d %s", res.StatusCode, body)
	}
}
