package environments

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/internal/middleware"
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
	endpoints := []environment.Endpoint{{EnvironmentID: testEnvironmentID, ContainerName: "frontend", HostPort: 8080, ContainerPort: 3000}}
	rec := postOpen(t, newOpenTestHandler(nil, row, endpoints))
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
	if !strings.Contains(rec.Body.String(), "access_token") {
		t.Fatal("expected bootstrap form")
	}
}
