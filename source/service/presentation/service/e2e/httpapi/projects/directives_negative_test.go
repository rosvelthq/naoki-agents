//go:build integration

package projects

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"naokiagents/service/presentation/service/e2e/internal/httpclient"
	"naokiagents/service/presentation/service/e2e/internal/integration"
)

// Step 32 / routes 14–16: directives list pagination (L5) and HTTP error contracts (L4).

func errorJSON(t *testing.T, b []byte) string {
	t.Helper()
	var env struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(b, &env); err != nil {
		t.Fatalf("decode error json: %v", err)
	}
	return env.Error
}

// L5 — list directives pagination (Chunk + PaginationFromRequest).

func TestHTTPAPI_Projects_L5_DirectivesListPagination(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()
	deps := integration.Dependencies(t)

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("dir-l5-%d", time.Now().UnixNano()))
	projectName := fmt.Sprintf("proj-dir-l5-%d", time.Now().UnixNano())
	resCreate := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects", strings.NewReader(fmt.Sprintf(`{"name":%q}`, projectName)), sess.AccessToken, orgID)
	if resCreate.StatusCode != http.StatusCreated {
		t.Fatalf("create project: %d %s", resCreate.StatusCode, httpclient.ReadBody(t, resCreate))
	}
	projectID := integration.ProjectIDByOrganizationAndName(t, deps.DB, orgID, projectName)

	addBody := `{"directives":[{"ref":"COMMAND:pag-one","content":"a"},{"ref":"COMMAND:pag-two","content":"b"}]}`
	resAdd := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects/"+projectID+"/directives", strings.NewReader(addBody), sess.AccessToken, orgID)
	if resAdd.StatusCode != http.StatusOK {
		t.Fatalf("add directives: %d %s", resAdd.StatusCode, httpclient.ReadBody(t, resAdd))
	}

	resWin := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+projectID+"/directives?offset=0&limit=1", nil, sess.AccessToken, orgID)
	bodyWin := httpclient.ReadBody(t, resWin)
	if resWin.StatusCode != http.StatusOK {
		t.Fatalf("GET directives window: %d, body = %s", resWin.StatusCode, bodyWin)
	}
	chunkWin := httpclient.DecodeJSON[struct {
		Offset int   `json:"offset"`
		Limit  int   `json:"limit"`
		Total  int   `json:"total"`
		Items  []any `json:"items"`
	}](t, bodyWin)
	if chunkWin.Limit != 1 || len(chunkWin.Items) > 1 || chunkWin.Total < 2 {
		t.Fatalf("directives window chunk = %+v", chunkWin)
	}

	resDefault := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+projectID+"/directives", nil, sess.AccessToken, orgID)
	bodyDefault := httpclient.ReadBody(t, resDefault)
	if resDefault.StatusCode != http.StatusOK {
		t.Fatalf("GET directives default: %d, body = %s", resDefault.StatusCode, bodyDefault)
	}
	chunkDefault := httpclient.DecodeJSON[struct {
		Limit int `json:"limit"`
	}](t, bodyDefault)
	if chunkDefault.Limit != 20 {
		t.Fatalf("default limit = %d, want 20", chunkDefault.Limit)
	}

	resClamp := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+projectID+"/directives?limit=9999", nil, sess.AccessToken, orgID)
	bodyClamp := httpclient.ReadBody(t, resClamp)
	if resClamp.StatusCode != http.StatusOK {
		t.Fatalf("GET directives clamp: %d, body = %s", resClamp.StatusCode, bodyClamp)
	}
	chunkClamp := httpclient.DecodeJSON[struct {
		Limit int `json:"limit"`
	}](t, bodyClamp)
	if chunkClamp.Limit != 1000 {
		t.Fatalf("clamped limit = %d, want 1000", chunkClamp.Limit)
	}

	resNegOff := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+projectID+"/directives?offset=-1&limit=10", nil, sess.AccessToken, orgID)
	bodyNegOff := httpclient.ReadBody(t, resNegOff)
	if resNegOff.StatusCode != http.StatusOK {
		t.Fatalf("GET directives negative offset: %d, body = %s", resNegOff.StatusCode, bodyNegOff)
	}
	chunkNegOff := httpclient.DecodeJSON[struct {
		Offset int `json:"offset"`
	}](t, bodyNegOff)
	if chunkNegOff.Offset != 0 {
		t.Fatalf("offset = %d, want 0 (clamped)", chunkNegOff.Offset)
	}
}

// L4 — errors on directives routes.

func TestHTTPAPI_Projects_L4_ListDirectivesUnknownProject(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("dir-l4-%d", time.Now().UnixNano()))
	unknown := "99999999-9999-4999-8999-999999999999"
	res := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects/"+unknown+"/directives", nil, sess.AccessToken, orgID)
	b := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("GET directives unknown project: status = %d, body = %s", res.StatusCode, b)
	}
	msg := errorJSON(t, b)
	want := fmt.Sprintf("project not found: %s", unknown)
	if msg != want {
		t.Fatalf("error = %q, want %q", msg, want)
	}
}

func TestHTTPAPI_Projects_L4_RemoveDirectiveUnknownID(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()
	deps := integration.Dependencies(t)

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("dir-rm-%d", time.Now().UnixNano()))
	projectName := fmt.Sprintf("proj-dir-rm-%d", time.Now().UnixNano())
	httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects", strings.NewReader(fmt.Sprintf(`{"name":%q}`, projectName)), sess.AccessToken, orgID)
	projectID := integration.ProjectIDByOrganizationAndName(t, deps.DB, orgID, projectName)

	unknownDir := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	res := httpclient.JSONRequest(t, http.MethodDelete, srv.URL+"/v1/projects/"+projectID+"/directives/"+unknownDir, nil, sess.AccessToken, orgID)
	b := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("DELETE unknown directive: status = %d, body = %s", res.StatusCode, b)
	}
	msg := errorJSON(t, b)
	if !strings.Contains(msg, "directive not found") {
		t.Fatalf("error = %q, want substring directive not found", msg)
	}
}

func TestHTTPAPI_Projects_L4_AddDirectivesMalformedJSON(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()
	deps := integration.Dependencies(t)

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("dir-json-%d", time.Now().UnixNano()))
	projectName := fmt.Sprintf("proj-dir-json-%d", time.Now().UnixNano())
	httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects", strings.NewReader(fmt.Sprintf(`{"name":%q}`, projectName)), sess.AccessToken, orgID)
	projectID := integration.ProjectIDByOrganizationAndName(t, deps.DB, orgID, projectName)

	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects/"+projectID+"/directives", strings.NewReader(`{`), sess.AccessToken, orgID)
	b := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST malformed JSON: status = %d, body = %s", res.StatusCode, b)
	}
	if errorJSON(t, b) == "" {
		t.Fatal("expected non-empty error")
	}
}

func TestHTTPAPI_Projects_L4_AddDirectivesEmptyArray(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()
	deps := integration.Dependencies(t)

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("dir-empty-%d", time.Now().UnixNano()))
	projectName := fmt.Sprintf("proj-dir-empty-%d", time.Now().UnixNano())
	httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects", strings.NewReader(fmt.Sprintf(`{"name":%q}`, projectName)), sess.AccessToken, orgID)
	projectID := integration.ProjectIDByOrganizationAndName(t, deps.DB, orgID, projectName)

	res := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects/"+projectID+"/directives", strings.NewReader(`{"directives":[]}`), sess.AccessToken, orgID)
	b := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("POST empty directives: status = %d, body = %s", res.StatusCode, b)
	}
	out := httpclient.DecodeJSON[struct {
		Directives []any `json:"directives"`
	}](t, b)
	if len(out.Directives) != 0 {
		t.Fatalf("directives = %v, want empty", out.Directives)
	}
}
