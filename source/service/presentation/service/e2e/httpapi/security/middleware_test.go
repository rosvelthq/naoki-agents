//go:build integration

package security

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/presentation/service/e2e/internal/httpclient"
	"naokiagents/service/presentation/service/e2e/internal/integration"
)

// Step 29: L2/L3 organization middleware and L2 auth on org-scoped routes.

func errorString(t *testing.T, b []byte) string {
	t.Helper()
	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(b, &body); err != nil {
		t.Fatalf("decode error json: %v", err)
	}
	return body.Error
}

// Org-scoped GET: /v1/projects.

func TestHTTPAPI_OrgMiddleware_MissingOrganizationHeader(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, _ := integration.SignupNewUser(t, srv.URL, "org-miss")
	res := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects", nil, sess.AccessToken, "")
	b := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400, body = %s", res.StatusCode, b)
	}
	if msg := errorString(t, b); msg != "missing X-Organization-Id header" {
		t.Fatalf("error = %q, want missing header", msg)
	}
}

func TestHTTPAPI_OrgMiddleware_InvalidOrganizationUUIDFormat(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, _ := integration.SignupNewUser(t, srv.URL, "org-badfmt")
	res := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects", nil, sess.AccessToken, "not-a-uuid")
	b := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400, body = %s", res.StatusCode, b)
	}
	if msg := errorString(t, b); msg != "invalid X-Organization-Id format" {
		t.Fatalf("error = %q, want invalid format", msg)
	}
}

func TestHTTPAPI_OrgMiddleware_WrongOrganizationForUser(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sessA, _ := integration.SignupNewUser(t, srv.URL, "org-a")
	_, orgB := integration.SignupNewUser(t, srv.URL, "org-b")

	res := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects", nil, sessA.AccessToken, orgB)
	b := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403, body = %s", res.StatusCode, b)
	}
	if msg := errorString(t, b); msg != "account does not belong to this organization" {
		t.Fatalf("error = %q", msg)
	}
}

// Valid UUID with no membership row → IsMember false → 403 (not 500).

func TestHTTPAPI_OrgMiddleware_UnrelatedOrganizationUUID(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	sess, _ := integration.SignupNewUser(t, srv.URL, "org-unrel")
	foreignOrg := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"

	res := httpclient.JSONRequest(t, http.MethodGet, srv.URL+"/v1/projects", nil, sess.AccessToken, foreignOrg)
	b := httpclient.ReadBody(t, res)
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403, body = %s", res.StatusCode, b)
	}
	if msg := errorString(t, b); msg != "account does not belong to this organization" {
		t.Fatalf("error = %q", msg)
	}
}

// Auth runs before org: no Authorization → 401 even when X-Organization-Id is set.

func TestHTTPAPI_AuthMiddleware_NoAuthorizationOnOrgRoute(t *testing.T) {
	h := integration.Mux(t)
	srv := httptest.NewServer(h)
	defer srv.Close()

	_, orgID := integration.SignupNewUser(t, srv.URL, "auth-none")

	req, err := http.NewRequest(http.MethodGet, srv.URL+"/v1/projects", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Organization-Id", orgID)

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401, body = %s", res.StatusCode, raw)
	}
	if msg := errorString(t, raw); msg != "missing authorization header" {
		t.Fatalf("error = %q, want missing authorization header", msg)
	}
}
