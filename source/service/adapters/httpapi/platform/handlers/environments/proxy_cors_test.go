package environments

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"naokiagents/service/core/domain/environment"
	"naokiagents/services/ecosystem"
)

func TestProxy_isAllowedSessionOrigin(t *testing.T) {
	p := &Proxy{cfg: ProxyConfig{AllowedSessionOrigins: []string{
		"http://127.0.0.1:8080",
		"http://localhost:5173",
	}}}

	if !p.isAllowedSessionOrigin("http://localhost:5173") {
		t.Fatal("expected workbench origin allowed")
	}
	if p.isAllowedSessionOrigin("http://evil.example") {
		t.Fatal("expected unknown origin rejected")
	}
}

func TestProxy_allowEnvironmentSessionCORS_rejectsUnknownOrigin(t *testing.T) {
	p := &Proxy{cfg: ProxyConfig{AllowedSessionOrigins: []string{"http://localhost:5173"}}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/_naoki/session", nil)
	req.Header.Set("Origin", "http://evil.example")
	p.allowEnvironmentSessionCORS(rec, req)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("expected no CORS header, got %q", got)
	}
}

func TestProxy_allowEnvironmentSessionCORS_allowsListedOrigin(t *testing.T) {
	p := &Proxy{cfg: ProxyConfig{AllowedSessionOrigins: []string{"http://localhost:5173"}}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/_naoki/session", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	p.allowEnvironmentSessionCORS(rec, req)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("Allow-Origin = %q", got)
	}
}

func TestProxy_siblingEnvironmentCORS(t *testing.T) {
	siblingRoute := "01932f4a-bbbb-4bbb-8ccc-2b3c4d5e6f7a"
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", Status: environment.StatusRunning}
	p, err := NewProxy(
		ProxyConfig{EnvironmentDomain: "localhost"},
		newRBACTestContainer(nil),
		fakeRouting{row: row, endpoints: []environment.Endpoint{
			{ID: testRouteID, EnvironmentID: testEnvironmentID, ContainerName: "frontend", HostPort: 8080, ContainerPort: 3000},
			{ID: siblingRoute, EnvironmentID: testEnvironmentID, ContainerName: "identity", HostPort: 8081, ContainerPort: 3000},
		}},
		nil,
		fakeAuth{},
		"test-session-secret",
	)
	if err != nil {
		t.Fatal(err)
	}

	siblingOrigin := "https://" + siblingRoute + ".naoki.localhost:8080"
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodOptions, "https://"+testRouteID+".naoki.localhost:8080/auth/realms/yasui/.well-known/openid-configuration", nil)
	req.Host = testRouteID + ".naoki.localhost:8080"
	req.Header.Set("Origin", siblingOrigin)
	req.Header.Set("Access-Control-Request-Method", "GET")
	p.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("next should not run for sibling OPTIONS")
	})).ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("code = %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != siblingOrigin {
		t.Fatalf("Allow-Origin = %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("Allow-Credentials = %q", got)
	}

	foreign := "https://01932f4a-cccc-4bbb-8ccc-2b3c4d5e6f7a.naoki.localhost:8080"
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodOptions, "https://"+testRouteID+".naoki.localhost:8080/api/v1/me", nil)
	req2.Host = testRouteID + ".naoki.localhost:8080"
	req2.Header.Set("Origin", foreign)
	req2.Header.Set("Access-Control-Request-Method", "GET")
	p.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("next must not run for unauthenticated foreign OPTIONS")
	})).ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("code = %d, want 401", rec2.Code)
	}
	if got := rec2.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("expected no CORS for foreign origin, got %q", got)
	}
}

func TestProxy_siblingOriginSkipsSessionCookie(t *testing.T) {
	siblingRoute := "01932f4a-bbbb-4bbb-8ccc-2b3c4d5e6f7a"
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", Status: environment.StatusRunning}
	env := &fakeEnvProvider{addr: "127.0.0.1:1"}
	p, err := NewProxy(
		ProxyConfig{EnvironmentDomain: "localhost"},
		newRBACTestContainer(nil),
		fakeRouting{row: row, endpoints: []environment.Endpoint{
			{ID: testRouteID, EnvironmentID: testEnvironmentID, ContainerName: "api", HostPort: 8080, ContainerPort: 54321, ContainerRef: "c1"},
			{ID: siblingRoute, EnvironmentID: testEnvironmentID, ContainerName: "web", HostPort: 8081, ContainerPort: 8080},
		}},
		env,
		fakeAuth{},
		"test-session-secret",
	)
	if err != nil {
		t.Fatal(err)
	}

	siblingOrigin := "https://" + siblingRoute + ".naoki.localhost:8080"
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://"+testRouteID+".naoki.localhost:8080/rest/v1/users", nil)
	req.Host = testRouteID + ".naoki.localhost:8080"
	req.Header.Set("Origin", siblingOrigin)
	p.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("next should not run")
	})).ServeHTTP(rec, req)
	if rec.Code == http.StatusUnauthorized {
		t.Fatalf("sibling Origin must not require session cookie, got 401")
	}
	if !env.called {
		t.Fatal("expected upstream resolve for sibling Origin")
	}
}

func TestProxy_authPathWithoutOriginRequiresCookie(t *testing.T) {
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", Status: environment.StatusBooting}
	p, err := NewProxy(
		ProxyConfig{EnvironmentDomain: "localhost"},
		newRBACTestContainer(nil),
		fakeRouting{row: row, endpoints: []environment.Endpoint{
			{ID: testRouteID, EnvironmentID: testEnvironmentID, ContainerName: "identity", HostPort: 8080, ContainerPort: 3000, ContainerRef: "c1"},
		}},
		&fakeEnvProvider{addr: "127.0.0.1:1"},
		fakeAuth{},
		"test-session-secret",
	)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://"+testRouteID+".naoki.localhost:8080/auth/realms/x/.well-known/openid-configuration", nil)
	req.Host = testRouteID + ".naoki.localhost:8080"
	p.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("next should not run")
	})).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("code = %d, want 401 (no Origin is navigation; cookie required)", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "not running") {
		t.Fatalf("must not leak run state: %s", rec.Body.String())
	}
}

func TestProxy_selfOriginRequiresCookie(t *testing.T) {
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", Status: environment.StatusRunning}
	env := &fakeEnvProvider{addr: "127.0.0.1:1"}
	p, err := NewProxy(
		ProxyConfig{EnvironmentDomain: "localhost"},
		newRBACTestContainer(nil),
		fakeRouting{row: row, endpoints: []environment.Endpoint{
			{ID: testRouteID, EnvironmentID: testEnvironmentID, ContainerName: "api", HostPort: 8080, ContainerPort: 54321, ContainerRef: "c1"},
		}},
		env,
		fakeAuth{},
		"test-session-secret",
	)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://"+testRouteID+".naoki.localhost:8080/rest/v1/users", nil)
	req.Host = testRouteID + ".naoki.localhost:8080"
	req.Header.Set("Origin", "https://"+testRouteID+".naoki.localhost:8080")
	p.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("next should not run")
	})).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("same-host Origin without cookie must 401, got %d", rec.Code)
	}
	if env.called {
		t.Fatal("must not resolve upstream without cookie for self Origin")
	}
}

func TestProxy_siblingOriginHidesNotRunning(t *testing.T) {
	siblingRoute := "01932f4a-bbbb-4bbb-8ccc-2b3c4d5e6f7a"
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", Status: environment.StatusBooting}
	p, err := NewProxy(
		ProxyConfig{EnvironmentDomain: "localhost"},
		newRBACTestContainer(nil),
		fakeRouting{row: row, endpoints: []environment.Endpoint{
			{ID: testRouteID, EnvironmentID: testEnvironmentID, ContainerName: "api", HostPort: 8080, ContainerPort: 54321, ContainerRef: "c1"},
			{ID: siblingRoute, EnvironmentID: testEnvironmentID, ContainerName: "web", HostPort: 8081, ContainerPort: 8080},
		}},
		&fakeEnvProvider{addr: "127.0.0.1:1"},
		fakeAuth{},
		"test-session-secret",
	)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://"+testRouteID+".naoki.localhost:8080/rest/v1/users", nil)
	req.Host = testRouteID + ".naoki.localhost:8080"
	req.Header.Set("Origin", "https://"+siblingRoute+".naoki.localhost:8080")
	p.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("next should not run")
	})).ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("code = %d, want 404 (hide not-running)", rec.Code)
	}
}

// fakeEnvProvider is the Ecosystems service as the proxy sees it: one verb. It
// records the coordinates because routing a request into another unit's port is a
// failure no status code would reveal.
type fakeEnvProvider struct {
	addr   string
	err    error
	called bool
	asked  []string
}

func (f *fakeEnvProvider) DialAddress(_ context.Context, ref ecosystem.UnitRef, unitPort uint16) (string, error) {
	f.called = true
	f.asked = append(f.asked, fmt.Sprintf("%s:%d", ref, unitPort))
	if f.err != nil {
		return "", f.err
	}
	return f.addr, nil
}

// A forged sibling Origin must not open a WebSocket without the session cookie:
// terminal (ttyd) and desktop (noVNC) previews are interactive only over WebSocket.
func TestProxy_siblingOriginWebSocketRequiresSessionCookie(t *testing.T) {
	siblingRoute := "01932f4a-bbbb-4bbb-8ccc-2b3c4d5e6f7a"
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", Status: environment.StatusRunning}
	env := &fakeEnvProvider{addr: "127.0.0.1:1"}
	p, err := NewProxy(
		ProxyConfig{EnvironmentDomain: "localhost"},
		newRBACTestContainer(nil),
		fakeRouting{row: row, endpoints: []environment.Endpoint{
			{ID: testRouteID, EnvironmentID: testEnvironmentID, ContainerName: "terminal", HostPort: 8080, ContainerPort: 7681, ContainerRef: "c1"},
			{ID: siblingRoute, EnvironmentID: testEnvironmentID, ContainerName: "web", HostPort: 8081, ContainerPort: 8080},
		}},
		env,
		fakeAuth{},
		"test-session-secret",
	)
	if err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://"+testRouteID+".naoki.localhost:8080/ws", nil)
	req.Host = testRouteID + ".naoki.localhost:8080"
	req.Header.Set("Origin", "https://"+siblingRoute+".naoki.localhost:8080")
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	p.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("next should not run")
	})).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("WebSocket with a sibling Origin and no cookie: code = %d, want 401", rec.Code)
	}
	if env.called {
		t.Fatal("upstream must not be reached without a session")
	}
}
