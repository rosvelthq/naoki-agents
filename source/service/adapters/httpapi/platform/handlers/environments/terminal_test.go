package environments

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/adapters/httpapi/platform/internal/middleware"
	envshared "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
	ecosystemmock "naokiagents/services/ecosystem/mock"
)

func TestTerminalTicketStoreIssueConsumeExpiryAndSingleUse(t *testing.T) {
	now := time.Date(2026, time.October, 14, 12, 0, 0, 0, time.UTC)
	store, err := newTerminalTicketStore("shared-environment-secret", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	value, err := store.issue(terminalTicket{AccountID: "acct-1", EnvironmentID: "env-1", Service: "web", ContainerRef: "unit-1"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := store.consume(value, "env-1", "web", "unit-1")
	if err != nil || got.AccountID != "acct-1" || got.Service != "web" {
		t.Fatalf("consume() = %+v, %v", got, err)
	}
	if _, err := store.consume(value, "env-1", "web", "unit-1"); !errors.Is(err, errInvalidTerminalTicket) {
		t.Fatalf("second consume error = %v", err)
	}

	expired, err := store.issue(terminalTicket{AccountID: "acct-1", EnvironmentID: "env-1", Service: "web", ContainerRef: "unit-1"})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(terminalTicketTTL)
	if _, err := store.consume(expired, "env-1", "web", "unit-1"); !errors.Is(err, errInvalidTerminalTicket) {
		t.Fatalf("expired consume error = %v", err)
	}

	bound, err := store.issue(terminalTicket{AccountID: "acct-1", EnvironmentID: "env-1", Service: "web", ContainerRef: "unit-1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.consume(bound, "env-2", "web", "unit-1"); !errors.Is(err, errInvalidTerminalTicket) {
		t.Fatalf("wrong environment consume error = %v", err)
	}
	if _, err := store.consume(bound, "env-1", "api", "unit-2"); !errors.Is(err, errInvalidTerminalTicket) {
		t.Fatalf("wrong service consume error = %v", err)
	}
	if _, err := store.consume(bound, "env-1", "web", "unit-1"); err != nil {
		t.Fatalf("host mismatch consumed valid ticket: %v", err)
	}
}

func TestTerminalTicketVerifiesAcrossReplicasAndRejectsTampering(t *testing.T) {
	now := time.Date(2026, time.October, 14, 12, 0, 0, 0, time.UTC)
	issuer, _ := newTerminalTicketStore("shared-environment-secret", func() time.Time { return now })
	consumer, _ := newTerminalTicketStore("shared-environment-secret", func() time.Time { return now })
	ticket, err := issuer.issue(terminalTicket{AccountID: "acct-1", EnvironmentID: "env-1", Service: "web", ContainerRef: "unit-1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := consumer.consume(ticket, "env-1", "web", "unit-1"); err != nil {
		t.Fatalf("another replica rejected ticket: %v", err)
	}
	replacement := "A"
	if strings.HasPrefix(ticket, replacement) {
		replacement = "B"
	}
	tampered := replacement + ticket[1:]
	if _, err := issuer.consume(tampered, "env-1", "web", "unit-1"); !errors.Is(err, errInvalidTerminalTicket) {
		t.Fatalf("tampered ticket error = %v", err)
	}
}

func TestTerminalAndPreviewTokensRejectEachOther(t *testing.T) {
	const secret = "shared-environment-secret"
	now := time.Now()
	terminals, _ := newTerminalTicketStore(secret, func() time.Time { return now })
	sessions, err := envshared.NewSessionTokenSigner(secret)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := sessions.Mint(envshared.SessionTokenClaims{AccountID: "acct-1", EnvironmentID: "env-1", ExpiresAt: now.Add(time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := terminals.consume(preview, "env-1", "web", "unit-1"); !errors.Is(err, errInvalidTerminalTicket) {
		t.Fatalf("terminal signer accepted preview token: %v", err)
	}
	terminal, err := terminals.issue(terminalTicket{AccountID: "acct-1", EnvironmentID: "env-1", Service: "web", ContainerRef: "unit-1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sessions.Verify(terminal); err == nil {
		t.Fatal("preview signer accepted terminal token")
	}
}

func TestIssueTerminalTicketReadOnlyUserGetsForbidden(t *testing.T) {
	handler := terminalTestHandler(t, output.ErrForbidden)
	recorder := issueTerminalTicket(t, handler)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestTerminalPreviewHostToMockEcosystemEchoesAndConsumesTicket(t *testing.T) {
	handler, proxy, _ := terminalTestFixture(t, nil, "http://api.example:8080")
	recorder := issueTerminalTicket(t, handler)
	if recorder.Code != http.StatusCreated {
		t.Fatalf("issue status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var issued struct {
		Ticket string `json:"ticket"`
		URL    string `json:"url"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &issued); err != nil || issued.Ticket == "" {
		t.Fatalf("decode ticket: %v body=%s", err, recorder.Body.String())
	}

	forwarded := false
	server := httptest.NewServer(proxy.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { forwarded = true })))
	defer server.Close()
	serverURL, _ := url.Parse(server.URL)
	dialer := websocket.Dialer{NetDialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, serverURL.Host)
	}}
	wsURL := issued.URL + "?ticket=" + url.QueryEscape(issued.Ticket)
	conn, _, err := dialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial terminal: %v", err)
	}
	if err := conn.WriteMessage(websocket.BinaryMessage, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	messageType, payload, err := conn.ReadMessage()
	if err != nil {
		t.Fatal(err)
	}
	if messageType != websocket.BinaryMessage || string(payload) != "hello" {
		t.Fatalf("echo = type %d %q", messageType, payload)
	}
	_ = conn.Close()
	if forwarded {
		t.Fatal("terminal path was forwarded upstream")
	}

	_, response, err := dialer.Dial(wsURL, nil)
	if err == nil {
		t.Fatal("single-use ticket unexpectedly connected twice")
	}
	if response == nil || response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("second dial response = %#v error=%v", response, err)
	}
}

func TestTerminalPreviewHostRejectsHostAndServiceMismatchAndCookieOnly(t *testing.T) {
	_, proxy, endpoint := terminalTestFixture(t, nil, "https://api.example")
	handler := proxy.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("terminal path must never be forwarded upstream")
	}))

	issue := func(environmentID, service, containerRef string) string {
		t.Helper()
		ticket, err := proxy.terminalTickets.issue(terminalTicket{
			AccountID: "acct-1", EnvironmentID: environmentID, Service: service, ContainerRef: containerRef,
		})
		if err != nil {
			t.Fatal(err)
		}
		return ticket
	}
	request := func(ticket string, cookie bool) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "https://"+envshared.PublicHost(endpoint.ID, "localhost")+terminalPath+"?ticket="+url.QueryEscape(ticket), nil)
		req.Host = envshared.PublicHost(endpoint.ID, "localhost")
		req.Header.Set("Connection", "Upgrade")
		req.Header.Set("Upgrade", "websocket")
		if cookie {
			req.AddCookie(&http.Cookie{Name: envshared.EnvironmentAccessCookieName(), Value: "preview-cookie-alone"})
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, req)
		return recorder
	}

	if got := request(issue("another-environment", endpoint.ContainerName, endpoint.ContainerRef), false); got.Code != http.StatusUnauthorized {
		t.Fatalf("environment mismatch status = %d body=%s", got.Code, got.Body.String())
	}
	if got := request(issue(testEnvironmentID, "api", endpoint.ContainerRef), false); got.Code != http.StatusUnauthorized {
		t.Fatalf("service mismatch status = %d body=%s", got.Code, got.Body.String())
	}
	if got := request(issue(testEnvironmentID, endpoint.ContainerName, "another-unit"), false); got.Code != http.StatusUnauthorized {
		t.Fatalf("container mismatch status = %d body=%s", got.Code, got.Body.String())
	}
	if got := request("", true); got.Code != http.StatusUnauthorized {
		t.Fatalf("cookie-only status = %d body=%s", got.Code, got.Body.String())
	}
}

func TestTerminalPreviewPathIsNeverForwarded(t *testing.T) {
	_, proxy, endpoint := terminalTestFixture(t, nil, "https://api.example")
	forwarded := false
	req := httptest.NewRequest(http.MethodGet, "https://"+envshared.PublicHost(endpoint.ID, "localhost")+terminalPath, nil)
	req.Host = envshared.PublicHost(endpoint.ID, "localhost")
	recorder := httptest.NewRecorder()
	proxy.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { forwarded = true })).ServeHTTP(recorder, req)
	if forwarded {
		t.Fatal("reserved terminal path was forwarded upstream")
	}
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestIssueTerminalTicketReturnsPreviewWebSocketURL(t *testing.T) {
	for _, test := range []struct {
		name, base, scheme string
	}{
		{name: "https", base: "https://api.rosvelt.com", scheme: "wss"},
		{name: "http with port", base: "http://127.0.0.1:8080", scheme: "ws"},
	} {
		t.Run(test.name, func(t *testing.T) {
			handler, _, endpoint := terminalTestFixture(t, nil, test.base)
			recorder := issueTerminalTicket(t, handler)
			var response struct {
				URL string `json:"url"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			public := envshared.PublicURL(endpoint.ID, "localhost", test.base)
			expected := strings.Replace(public, strings.Split(public, ":")[0]+"://", test.scheme+"://", 1) + terminalPath
			if response.URL != expected {
				t.Fatalf("url = %q, want %q", response.URL, expected)
			}
		})
	}
}

func TestIssueTerminalTicketUnsupportedDriver(t *testing.T) {
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", Status: environment.StatusRunning}
	handler := NewHandler(ProxyConfig{}, "", fakeAuth{}, newRBACTestContainer(nil), fakeRouting{row: row}).WithTerminal(unsupportedTerminals{}, output.Discard, "test-environment-session-secret")
	recorder := issueTerminalTicket(t, handler)
	if recorder.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d body=%s", recorder.Code, recorder.Body.String())
	}
}

func terminalTestHandler(t *testing.T, enforceErr error) *Handler {
	handler, _, _ := terminalTestFixture(t, enforceErr, "")
	return handler
}

func terminalTestFixture(t *testing.T, enforceErr error, publicBaseURL string) (*Handler, *Proxy, environment.Endpoint) {
	t.Helper()
	adapter, err := ecosystemmock.New()
	if err != nil {
		t.Fatal(err)
	}
	provisioned, err := adapter.Provision(context.Background(), ecosystem.Spec{
		Name:  "terminal-test",
		Units: []ecosystem.Unit{{Name: "web", Image: "test:latest", Net: ecosystem.NetNone}},
	})
	if err != nil {
		t.Fatal(err)
	}
	unit, ok := provisioned.Unit("web")
	if !ok {
		t.Fatal("mock unit missing")
	}
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", Status: environment.StatusRunning}
	endpoint := environment.Endpoint{ID: testRouteID, EnvironmentID: testEnvironmentID, ContainerName: "web", ContainerRef: string(unit.Ref)}
	routing := fakeRouting{row: row, endpoints: []environment.Endpoint{endpoint}}
	container := newRBACTestContainer(enforceErr)
	handler := NewHandler(ProxyConfig{EnvironmentDomain: "localhost"}, publicBaseURL, fakeAuth{}, container, routing).WithTerminal(adapter, output.Discard, "test-environment-session-secret")
	proxy, err := NewProxy(ProxyConfig{EnvironmentDomain: "localhost", PublicBaseURL: publicBaseURL}, container, routing, adapter, fakeAuth{}, "test-environment-session-secret")
	if err != nil {
		t.Fatal(err)
	}
	return handler, proxy, endpoint
}

func issueTerminalTicket(t *testing.T, handler *Handler) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/v1/environments/"+testEnvironmentID+"/terminal-tickets", strings.NewReader(`{"service":"web"}`))
	request.SetPathValue("environmentId", testEnvironmentID)
	request = request.WithContext(authctx.WithAccount(request.Context(), &auth.Account{ID: "acct-1"}))
	recorder := httptest.NewRecorder()
	middleware.Scope(handler.container)(http.HandlerFunc(handler.IssueTerminalTicket)).ServeHTTP(recorder, request)
	return recorder
}

type unsupportedTerminals struct{}

func (unsupportedTerminals) Declaration() ecosystem.Declaration {
	return ecosystem.Declaration{Driver: "unsupported"}
}

func (unsupportedTerminals) Terminal(context.Context, ecosystem.UnitRef, ecosystem.TerminalOptions) (ecosystem.TerminalSession, error) {
	return nil, ecosystem.Errorf(ecosystem.CodeUnsupported, "Terminal", "unsupported")
}
