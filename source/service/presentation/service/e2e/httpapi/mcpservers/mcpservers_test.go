//go:build integration

package mcpservers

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

// MCP servers over HTTP: the org catalog (routes 327-338) and the OAuth
// bounce (route 73).
//
// The suite must behave the same whether MCP OAuth is configured or not,
// because it is: locally presentation/service/.env supplies
// EXTERNALS__MCP__OAUTH__STATE_SECRET (OAuth on, the upsert probe runs), and
// in CI there is no .env (OAuth off, no probe). Every server registered here
// therefore points at a local httptest URL that serves no OAuth metadata, so
// discovery fails either way — blocked by the SSRF guard on a private range,
// or 404 on the well-known — and the computed status is StatusStatic in both
// worlds. Routes that only exist when OAuth is wired are skipped, not failed.

type mcpServerDTO struct {
	Name          string            `json:"name"`
	URL           string            `json:"url"`
	Description   string            `json:"description"`
	Enabled       bool              `json:"enabled"`
	IsOrgScoped   bool              `json:"is_org_scoped"`
	IsAllProjects bool              `json:"is_all_projects"`
	Headers       map[string]string `json:"headers"`
	ProjectIDs    []string          `json:"project_ids"`
	Status        string            `json:"status"`
}

type mcpServersResponse struct {
	Servers []mcpServerDTO `json:"servers"`
}

// deadEndMCP is an https endpoint that answers 404 to every well-known
// probe, so OAuth discovery cannot succeed against it.
func deadEndMCP(t *testing.T) string {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "no oauth here", http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/mcp"
}

func upsert(t *testing.T, baseURL, token, orgID, name, body string) *http.Response {
	t.Helper()
	return httpclient.JSONRequest(t, http.MethodPut, baseURL+"/v1/mcp-servers/"+name, strings.NewReader(body), token, orgID)
}

func list(t *testing.T, baseURL, token, orgID string) mcpServersResponse {
	t.Helper()
	res := httpclient.JSONRequest(t, http.MethodGet, baseURL+"/v1/mcp-servers", nil, token, orgID)
	b := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("list mcp servers: %d %s", res.StatusCode, b)
	}
	return httpclient.DecodeJSON[mcpServersResponse](t, b)
}

func find(servers []mcpServerDTO, name string) (mcpServerDTO, bool) {
	for _, s := range servers {
		if s.Name == name {
			return s, true
		}
	}
	return mcpServerDTO{}, false
}

// L1: register a server, see it in the catalog, remove it. Header VALUES must
// never come back — the repository stores them encrypted and the DTO carries
// keys only.
func TestHTTPAPI_McpServers_L1_UpsertListDelete(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("mcp-%d", time.Now().UnixNano()))
	name := fmt.Sprintf("srv-%d", time.Now().UnixNano())
	url := deadEndMCP(t)

	body := fmt.Sprintf(`{"url":%q,"description":"e2e","is_org_scoped":true,"headers":{"Authorization":"Bearer sk-e2e-secret","X-Tenant":"acme"}}`, url)
	res := upsert(t, srv.URL, sess.AccessToken, orgID, name, body)
	if b := httpclient.ReadBody(t, res); res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated {
		t.Fatalf("upsert: %d %s", res.StatusCode, b)
	}

	got, ok := find(list(t, srv.URL, sess.AccessToken, orgID).Servers, name)
	if !ok {
		t.Fatalf("server %q missing from the catalog", name)
	}
	if got.URL != url || !got.IsOrgScoped || !got.Enabled {
		t.Fatalf("server = %+v", got)
	}
	if got.Status != "static" {
		t.Fatalf("status = %q, want static (no discovery can be cached against a dead end)", got.Status)
	}
	if len(got.Headers) != 2 {
		t.Fatalf("header keys = %v, want the two configured keys", got.Headers)
	}
	for k, v := range got.Headers {
		if v != "" {
			t.Fatalf("header %q leaked its value over the API: %q", k, v)
		}
	}

	del := httpclient.JSONRequest(t, http.MethodDelete, srv.URL+"/v1/mcp-servers/"+name, nil, sess.AccessToken, orgID)
	if b := httpclient.ReadBody(t, del); del.StatusCode != http.StatusOK && del.StatusCode != http.StatusNoContent {
		t.Fatalf("delete: %d %s", del.StatusCode, b)
	}
	if _, still := find(list(t, srv.URL, sess.AccessToken, orgID).Servers, name); still {
		t.Fatal("server still listed after delete")
	}
}

// L2: a server that is not all-projects becomes visible to one project only
// through an explicit link, and the link is reversible.
func TestHTTPAPI_McpServers_L2_LinkAndUnlinkProject(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("mcpl-%d", time.Now().UnixNano()))
	deps := integration.Dependencies(t)

	projectName := fmt.Sprintf("mcp-proj-%d", time.Now().UnixNano())
	resP := httpclient.JSONRequest(t, http.MethodPost, srv.URL+"/v1/projects", strings.NewReader(fmt.Sprintf(`{"name":%q}`, projectName)), sess.AccessToken, orgID)
	if b := httpclient.ReadBody(t, resP); resP.StatusCode != http.StatusCreated {
		t.Fatalf("create project: %d %s", resP.StatusCode, b)
	}
	projectID := integration.ProjectIDByOrganizationAndName(t, deps.DB, orgID, projectName)

	name := fmt.Sprintf("srv-%d", time.Now().UnixNano())
	body := fmt.Sprintf(`{"url":%q,"is_org_scoped":false,"is_all_projects":false}`, deadEndMCP(t))
	if res := upsert(t, srv.URL, sess.AccessToken, orgID, name, body); res.StatusCode >= 300 {
		t.Fatalf("upsert: %d %s", res.StatusCode, httpclient.ReadBody(t, res))
	}

	if got, _ := find(list(t, srv.URL, sess.AccessToken, orgID).Servers, name); len(got.ProjectIDs) != 0 {
		t.Fatalf("project_ids before link = %v, want empty", got.ProjectIDs)
	}

	linkURL := srv.URL + "/v1/projects/" + projectID + "/mcp-servers/" + name + "/link"
	if res := httpclient.JSONRequest(t, http.MethodPut, linkURL, nil, sess.AccessToken, orgID); res.StatusCode >= 300 {
		t.Fatalf("link: %d %s", res.StatusCode, httpclient.ReadBody(t, res))
	}
	got, _ := find(list(t, srv.URL, sess.AccessToken, orgID).Servers, name)
	if len(got.ProjectIDs) != 1 || got.ProjectIDs[0] != projectID {
		t.Fatalf("project_ids after link = %v, want [%s]", got.ProjectIDs, projectID)
	}

	if res := httpclient.JSONRequest(t, http.MethodDelete, linkURL, nil, sess.AccessToken, orgID); res.StatusCode >= 300 {
		t.Fatalf("unlink: %d %s", res.StatusCode, httpclient.ReadBody(t, res))
	}
	if got, _ := find(list(t, srv.URL, sess.AccessToken, orgID).Servers, name); len(got.ProjectIDs) != 0 {
		t.Fatalf("project_ids after unlink = %v, want empty", got.ProjectIDs)
	}
}

// L4: the public OAuth callback is a pure bounce — it never exchanges the
// code, it forwards the whole query to the workbench, which then calls
// oauth/complete with a session. Guards that the code and state survive the
// hop; losing either silently breaks every Connect.
func TestHTTPAPI_McpOAuth_L4_CallbackForwardsQueryVerbatim(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(srv.URL + "/v1/mcp/oauth/callback?code=the-code&state=the-state")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	if res.StatusCode == http.StatusNotImplemented {
		t.Skip("EXTERNALS__MCP__OAUTH__CALLBACK_REDIRECT_URL unset (CI without .env): nothing to bounce to")
	}
	if res.StatusCode != http.StatusFound {
		t.Fatalf("callback status = %d, want 302", res.StatusCode)
	}
	loc := res.Header.Get("Location")
	for _, want := range []string{"code=the-code", "state=the-state"} {
		if !strings.Contains(loc, want) {
			t.Fatalf("callback dropped %q from the redirect: %s", want, loc)
		}
	}
}

// L4: oauth/complete must reject a state it did not sign. The signature also
// binds the account that started the handshake, so a forged or replayed state
// cannot land tokens on somebody else's server.
func TestHTTPAPI_McpOAuth_L4_CompleteRejectsForgedState(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, orgID := integration.SignupNewUser(t, srv.URL, fmt.Sprintf("mcpo-%d", time.Now().UnixNano()))
	name := fmt.Sprintf("srv-%d", time.Now().UnixNano())
	body := fmt.Sprintf(`{"url":%q,"is_org_scoped":true}`, deadEndMCP(t))
	if res := upsert(t, srv.URL, sess.AccessToken, orgID, name, body); res.StatusCode >= 300 {
		t.Fatalf("upsert: %d %s", res.StatusCode, httpclient.ReadBody(t, res))
	}

	res := httpclient.JSONRequest(t, http.MethodPost,
		srv.URL+"/v1/mcp-servers/"+name+"/oauth/complete",
		strings.NewReader(`{"code":"stolen-code","state":"forged.state.value"}`),
		sess.AccessToken, orgID)
	b := httpclient.ReadBody(t, res)

	if res.StatusCode == http.StatusNotFound {
		t.Skip("oauth routes are only registered when MCP OAuth is configured")
	}
	if res.StatusCode < 400 {
		t.Fatalf("forged state accepted: %d %s", res.StatusCode, b)
	}
}
