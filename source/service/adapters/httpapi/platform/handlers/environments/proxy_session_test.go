package environments

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	envshared "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

const (
	testEnvironmentID = "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7a"
	testRouteID       = "01932f4a-aaaa-4bbb-8ccc-2b3c4d5e6f7a"
)

type fakeScopeCtx struct{ org string }

func (f *fakeScopeCtx) OrganizationID() string      { return f.org }
func (f *fakeScopeCtx) SetOrganizationID(id string) { f.org = id }

type fakeEnforcer struct {
	output.PermissionEnforcer
	err error
}

func (f fakeEnforcer) CanInProject(context.Context, string, string, string, string) error {
	return f.err
}

type fakeAuth struct {
	output.AuthProvider
	err error
}

func (f fakeAuth) ValidateToken(context.Context, string) (*auth.Account, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &auth.Account{ID: "acct-1"}, nil
}

type fakeRouting struct {
	row       *environment.Environment
	endpoints []environment.Endpoint
}

func (f fakeRouting) GetByID(_ context.Context, id string) (*environment.Environment, error) {
	if f.row == nil || f.row.ID != id {
		return f.row, nil // keep prior test behavior when nil row
	}
	return f.row, nil
}

func (f fakeRouting) GetEndpointByID(_ context.Context, endpointID string) (*environment.Endpoint, error) {
	for i := range f.endpoints {
		if f.endpoints[i].ID == endpointID {
			ep := f.endpoints[i]
			return &ep, nil
		}
	}
	if endpointID == testRouteID && f.row != nil {
		return &environment.Endpoint{
			ID:            testRouteID,
			EnvironmentID: f.row.ID,
			ContainerName: "frontend",
			HostPort:      8080,
			ContainerPort: 3000,
		}, nil
	}
	return nil, nil
}

func (f fakeRouting) ListEndpoints(context.Context, string) ([]environment.Endpoint, error) {
	return f.endpoints, nil
}

func newRBACTestContainer(enforceErr error) *di.Container {
	b := di.NewBuilder()
	_ = di.AddScoped(b, func(di.Resolver) (input.ScopeContext, error) {
		return &fakeScopeCtx{}, nil
	})
	_ = di.AddScoped(b, func(di.Resolver) (output.PermissionEnforcer, error) {
		return fakeEnforcer{err: enforceErr}, nil
	})
	return b.Build()
}

func newSessionTestProxy(t *testing.T, enforceErr error, row *environment.Environment) http.Handler {
	t.Helper()
	p, err := NewProxy(
		ProxyConfig{EnvironmentDomain: "localhost"},
		newRBACTestContainer(enforceErr),
		fakeRouting{row: row},
		nil,
		fakeAuth{},
		"test-session-secret",
	)
	if err != nil {
		t.Fatal(err)
	}
	return p.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
}

func postSession(t *testing.T, h http.Handler) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(
		http.MethodPost,
		"http://"+testRouteID+".environments.localhost"+envshared.SessionPath,
		strings.NewReader("access_token=tok"),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func sessionCookieHeader(rec *httptest.ResponseRecorder) string {
	for _, c := range rec.Result().Cookies() {
		if c.Name == envshared.EnvironmentAccessCookieName() {
			return c.Value
		}
	}
	return ""
}

func TestHandleSession_MintsCookieForAuthorizedAccount(t *testing.T) {
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", Status: environment.StatusRunning}
	rec := postSession(t, newSessionTestProxy(t, nil, row))
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d", rec.Code)
	}
	if sessionCookieHeader(rec) == "" {
		t.Fatal("expected session cookie")
	}
}

func TestHandleSession_DeniesWithoutEnvironmentRead(t *testing.T) {
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", Status: environment.StatusRunning}
	rec := postSession(t, newSessionTestProxy(t, output.ErrForbidden, row))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("code = %d, want 404", rec.Code)
	}
	if sessionCookieHeader(rec) != "" {
		t.Fatal("expected no session cookie for denied account")
	}
}

// Status is only reported after RBAC: authorized accounts get 502 while the
// environment is not running, and no cookie is minted (same gate as /open).
func TestHandleSession_NotRunningIs502WithoutCookie(t *testing.T) {
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", Status: environment.StatusBooting}
	rec := postSession(t, newSessionTestProxy(t, nil, row))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("code = %d, want 502", rec.Code)
	}
	if sessionCookieHeader(rec) != "" {
		t.Fatal("expected no session cookie while not running")
	}
}

func TestHandleSession_UnknownEnvironmentIs404(t *testing.T) {
	rec := postSession(t, newSessionTestProxy(t, nil, nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("code = %d, want 404", rec.Code)
	}
	if sessionCookieHeader(rec) != "" {
		t.Fatal("expected no session cookie")
	}
}
