package environments

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	envshared "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/domain/environment"
	"naokiagents/services/ecosystem"
)

// TestProxy_upstreamAsksForTheUnitsOwnPort is the assertion that routing depends
// on. The row holds two numbers and they are not interchangeable: ContainerPort is
// the port inside the unit, which is what the driver was asked to publish;
// HostPort is what it became outside. Asking the driver about the outside number
// makes it resolve a port the unit never declared — for docker that means an
// address on the ecosystem network where nothing listens, which is a 502 for a
// healthy environment.
func TestProxy_upstreamAsksForTheUnitsOwnPort(t *testing.T) {
	env := &fakeEnvProvider{addr: "127.0.0.1:34011"}
	p := &Proxy{env: env}

	got, err := p.upstreamFor(context.Background(), &environment.Endpoint{
		ID: "ep-1", ContainerRef: "ctr-api", HostPort: 34011, ContainerPort: 3000,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != "127.0.0.1:34011" {
		t.Fatalf("upstream = %q", got)
	}
	if len(env.asked) != 1 || env.asked[0] != "ctr-api:3000" {
		t.Fatalf("asked = %v, want the unit ref and the port inside the unit", env.asked)
	}
}

func TestProxy_upstreamRefusesAPortNoDriverCouldHavePublished(t *testing.T) {
	cases := []struct {
		name string
		port int
	}{
		{"zero", 0},
		{"negative", -1},
		// A row carrying this was never a port. Truncating to uint16 would turn it
		// into 1, which is a different port that a driver would answer about.
		{"beyond a port", 65536 + 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := &fakeEnvProvider{addr: "127.0.0.1:1"}
			p := &Proxy{env: env}

			if _, err := p.upstreamFor(context.Background(), &environment.Endpoint{
				ID: "ep-1", ContainerRef: "ctr-api", ContainerPort: tc.port,
			}); err == nil {
				t.Fatal("expected a refusal")
			}
			if len(env.asked) != 0 {
				t.Fatalf("driver was asked anyway: %v", env.asked)
			}
		})
	}
}

func TestProxy_upstreamWithoutAServiceIsAnError(t *testing.T) {
	p := &Proxy{}
	if _, err := p.upstreamFor(context.Background(), &environment.Endpoint{
		ID: "ep-1", ContainerRef: "ctr-api", ContainerPort: 3000,
	}); err == nil {
		t.Fatal("expected an error rather than an empty upstream")
	}
}

// TestProxy_driverThatCannotAnswerIsNotAProxiedRequest covers the mock driver in
// production shape: it does not declare CapDialAddress, so the service refuses
// with UNSUPPORTED. The request must end as a refusal and never reach a dial —
// the same outcome as today, where the mock reports 127.0.0.1 on a port nothing
// listens on, reached one connection later.
func TestProxy_driverThatCannotAnswerIsNotAProxiedRequest(t *testing.T) {
	siblingRoute := "01932f4a-bbbb-4bbb-8ccc-2b3c4d5e6f7a"
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", Status: environment.StatusRunning}
	env := &fakeEnvProvider{err: ecosystem.Errorf(ecosystem.CodeUnsupported, "DialAddress", "driver %q does not declare %s", "mock", ecosystem.CapDialAddress)}
	p, err := NewProxy(
		ProxyConfig{EnvironmentDomain: "localhost"},
		newRBACTestContainer(nil),
		fakeRouting{row: row, endpoints: []environment.Endpoint{
			{ID: testRouteID, EnvironmentID: testEnvironmentID, ContainerName: "api", HostPort: 8080, ContainerPort: 3000, ContainerRef: "c1"},
			{ID: siblingRoute, EnvironmentID: testEnvironmentID, ContainerName: "web", HostPort: 8081, ContainerPort: 3000},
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
	req.Header.Set("Origin", "https://"+siblingRoute+".naoki.localhost:8080")
	p.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("next must not run for an environment host")
	})).ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("code = %d, want 404 (this path hides operational state)", rec.Code)
	}
	if !env.called {
		t.Fatal("the service was never asked")
	}
}

// TestProxy_authenticatedRequestFailsClosedWhenTheAddressCannotBeResolved is the
// other half of the refusal. With a valid session cookie the caller is allowed to
// know the environment exists, so the answer is 502 and not 404 — but it must
// still be an answer, not a proxy attempt against an empty upstream, which is how
// a resolve failure would turn into a request against this very process.
func TestProxy_authenticatedRequestFailsClosedWhenTheAddressCannotBeResolved(t *testing.T) {
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", Status: environment.StatusRunning}
	env := &fakeEnvProvider{err: ecosystem.Errorf(ecosystem.CodeNotFound, "DialAddress", "no unit here")}
	p, err := NewProxy(
		ProxyConfig{EnvironmentDomain: "localhost"},
		newRBACTestContainer(nil),
		fakeRouting{row: row, endpoints: []environment.Endpoint{
			{ID: testRouteID, EnvironmentID: testEnvironmentID, ContainerName: "api", HostPort: 8080, ContainerPort: 3000, ContainerRef: "c1"},
		}},
		env,
		fakeAuth{},
		"test-session-secret",
	)
	if err != nil {
		t.Fatal(err)
	}
	h := p.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("next must not run for an environment host")
	}))

	cookie := sessionCookieHeader(postSession(t, h))
	if cookie == "" {
		t.Fatal("no session cookie minted; the rest of this test would prove nothing")
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "https://"+testRouteID+".naoki.localhost:8080/rest/v1/users", nil)
	req.Host = testRouteID + ".naoki.localhost:8080"
	req.AddCookie(&http.Cookie{Name: envshared.EnvironmentAccessCookieName(), Value: cookie})
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("code = %d, want 502: %s", rec.Code, rec.Body.String())
	}
	// The status alone does not distinguish the two outcomes: proxying to an empty
	// upstream also ends in 502, after attempting a connection to a garbage address.
	// The body is what says the request was refused before anything was dialled.
	if !strings.Contains(rec.Body.String(), "upstream resolve failed") {
		t.Fatalf("body = %q, want the refusal and not a failed dial", rec.Body.String())
	}
	if !env.called {
		t.Fatal("the service was never asked")
	}
}
