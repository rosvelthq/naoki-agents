package environments

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/internal/middleware"
	envshared "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
)

func postOpen(t *testing.T, h *Handler) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(
		http.MethodPost,
		"/v1/environments/"+testEnvironmentID+"/open",
		strings.NewReader("access_token=tok"),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetPathValue("environmentId", testEnvironmentID)
	rec := httptest.NewRecorder()
	middleware.Scope(h.container)(http.HandlerFunc(h.OpenEnvironment)).ServeHTTP(rec, req)
	return rec
}

func newOpenTestHandler(enforceErr error, row *environment.Environment, endpoints []environment.Endpoint) *Handler {
	return NewHandler(
		ProxyConfig{EnvironmentDomain: "localhost"},
		"http://127.0.0.1:8080",
		fakeAuth{},
		newRBACTestContainer(enforceErr),
		fakeRouting{row: row, endpoints: endpoints},
	)
}

// Without environment:read the response must be 404 even when the environment is
// not RUNNING — a 502 would let any authenticated user probe environment existence.
func TestOpenEnvironment_ForbiddenHidesOperationalState(t *testing.T) {
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", Status: environment.StatusBooting}
	rec := postOpen(t, newOpenTestHandler(output.ErrForbidden, row, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("code = %d, want 404", rec.Code)
	}
}

func TestOpenEnvironment_AuthorizedSeesNotRunning(t *testing.T) {
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", Status: environment.StatusBooting}
	rec := postOpen(t, newOpenTestHandler(nil, row, nil))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("code = %d, want 502", rec.Code)
	}
}

func TestOpenEnvironment_BootstrapHTMLIsNotCacheable(t *testing.T) {
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", Status: environment.StatusRunning}
	endpoints := []environment.Endpoint{
		{ID: testRouteID, EnvironmentID: testEnvironmentID, ContainerName: "frontend", HostPort: 8080, ContainerPort: 3000},
		{ID: "01932f4a-bbbb-4bbb-8ccc-2b3c4d5e6f7a", EnvironmentID: testEnvironmentID, ContainerName: "identity", HostPort: 8081, ContainerPort: 3000},
	}
	rec := postOpen(t, newOpenTestHandler(nil, row, endpoints))
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `name="access_token"`) {
		t.Fatal("expected bootstrap form with access_token")
	}
	if !strings.Contains(body, `id="naoki_entry"`) {
		t.Fatal("expected entry session form")
	}
	if !strings.Contains(body, envshared.PublicHost(testRouteID, "localhost")) {
		t.Fatalf("expected entry route host in body: %s", body)
	}
	if !strings.Contains(body, "/_naoki/bootstrap-siblings") {
		t.Fatal("expected bootstrap-siblings redirect on entry form")
	}
	if strings.Contains(body, `target="naoki_sib_`) {
		t.Fatal("open HTML must not iframe-POST siblings (wrong CHIPS partition)")
	}
	if !strings.Contains(body, "/_naoki/session") {
		t.Fatal("expected session bootstrap URLs")
	}
}
