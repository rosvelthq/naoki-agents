package environments

import (
	"bufio"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"naokiagents/service/adapters/httpapi/platform/internal/middleware"
	envshared "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/previewagent"
)

var errForbiddenForTest = output.ErrForbidden

func openWithScope(h *Handler, w http.ResponseWriter, r *http.Request) {
	middleware.Scope(h.container)(http.HandlerFunc(h.OpenEnvironment)).ServeHTTP(w, r)
}

const testAppOrigin = "https://app.example.com"

// upstreamLog records what the upstream app saw, per request path.
type upstreamLog struct {
	mu   sync.Mutex
	seen map[string]http.Header
}

func (u *upstreamLog) record(r *http.Request) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.seen == nil {
		u.seen = map[string]http.Header{}
	}
	u.seen[r.URL.Path] = r.Header.Clone()
}

func (u *upstreamLog) header(path string) (http.Header, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	h, ok := u.seen[path]
	return h, ok
}

const testPage = "<!DOCTYPE html><html lang=\"en\"><head><title>t</title></head><body>hi</body></html>"

// newAgentUpstream serves the shapes the injection matrix needs.
func newAgentUpstream(t *testing.T, log *upstreamLog) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.record(r)
		switch r.URL.Path {
		case "/", "/page":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("ETag", `"abc"`)
			w.Header().Set("Content-Length", fmt.Sprint(len(testPage)))
			_, _ = io.WriteString(w, testPage)
		case "/json":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"html":"<head>"}`)
		case "/text":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = io.WriteString(w, "<head>")
		case "/missing":
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, testPage)
		case "/gzip":
			// An upstream that compresses even without Accept-Encoding.
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Content-Encoding", "gzip")
			gz := gzip.NewWriter(w)
			_, _ = io.WriteString(gz, testPage)
			_ = gz.Close()
		case "/stream":
			// SSR-style streaming: doctype first, the head a flush later.
			w.Header().Set("Content-Type", "text/html")
			f := w.(http.Flusher)
			_, _ = io.WriteString(w, "<!DOCTYPE html>\n")
			f.Flush()
			time.Sleep(20 * time.Millisecond)
			_, _ = io.WriteString(w, "<html><head><meta charset=\"utf-8\">")
			f.Flush()
			time.Sleep(20 * time.Millisecond)
			_, _ = io.WriteString(w, "</head><body>streamed</body></html>")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newAgentTestProxy(t *testing.T, upstreamAddr string) *Proxy {
	t.Helper()
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", Status: environment.StatusRunning}
	p, err := NewProxy(
		ProxyConfig{
			EnvironmentDomain:     "localhost",
			AllowedSessionOrigins: []string{"http://localhost:5173"},
			PreviewToolsOrigins:   []string{testAppOrigin},
		},
		newRBACTestContainer(nil),
		fakeRouting{row: row, endpoints: []environment.Endpoint{
			{ID: testRouteID, EnvironmentID: testEnvironmentID, ContainerName: "web", HostPort: 8080, ContainerPort: 3000, ContainerRef: "c1"},
		}},
		&fakeEnvProvider{addr: upstreamAddr},
		fakeAuth{},
		"test-session-secret",
	)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func mintTestSession(t *testing.T, p *Proxy, tools bool) string {
	t.Helper()
	tok, err := p.sessionTokens.Mint(envshared.SessionTokenClaims{
		AccountID: "acct-1", EnvironmentID: testEnvironmentID, PreviewTools: tools,
	})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func envRequest(method, path, cookie string) *http.Request {
	req := httptest.NewRequest(method, "https://"+testRouteID+".naoki.localhost:8080"+path, nil)
	req.Host = testRouteID + ".naoki.localhost:8080"
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: envshared.EnvironmentAccessCookieName(), Value: cookie})
	}
	return req
}

func navigate(req *http.Request, dest string) *http.Request {
	req.Header.Set("Sec-Fetch-Dest", dest)
	req.Header.Set("Sec-Fetch-Mode", "navigate")
	req.Header.Set("Accept-Encoding", "gzip, br")
	req.Header.Set("If-None-Match", `"abc"`)
	return req
}

func serveEnv(p *Proxy, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	p.Wrap(http.NotFoundHandler()).ServeHTTP(rec, req)
	return rec
}

func TestPreviewAgent_injectionMatrix(t *testing.T) {
	log := &upstreamLog{}
	up := newAgentUpstream(t, log)
	p := newAgentTestProxy(t, up.Listener.Addr().String())
	withTools := mintTestSession(t, p, true)
	withoutTools := mintTestSession(t, p, false)
	tag := p.agent.Tag()

	cases := []struct {
		name   string
		method string
		path   string
		cookie string
		dest   string // "" = no Sec-Fetch headers
		mode   string // overrides navigate when set
		// strip: the request alone qualifies, so the upstream is asked for an
		// identity body; inject: the response qualifies too.
		strip  bool
		inject bool
	}{
		{name: "iframe navigation", method: http.MethodGet, path: "/page", cookie: withTools, dest: "iframe", strip: true, inject: true},
		{name: "document navigation", method: http.MethodGet, path: "/page", cookie: withTools, dest: "document", strip: true, inject: true},
		{name: "no opt-in", method: http.MethodGet, path: "/page", cookie: withoutTools, dest: "iframe"},
		{name: "no sec-fetch headers", method: http.MethodGet, path: "/page", cookie: withTools},
		{name: "script destination", method: http.MethodGet, path: "/page", cookie: withTools, dest: "script"},
		{name: "embed destination", method: http.MethodGet, path: "/page", cookie: withTools, dest: "embed"},
		{name: "cors mode", method: http.MethodGet, path: "/page", cookie: withTools, dest: "document", mode: "cors"},
		{name: "head method", method: http.MethodHead, path: "/page", cookie: withTools, dest: "document"},
		{name: "json content", method: http.MethodGet, path: "/json", cookie: withTools, dest: "document", strip: true},
		{name: "text content", method: http.MethodGet, path: "/text", cookie: withTools, dest: "document", strip: true},
		{name: "non-200", method: http.MethodGet, path: "/missing", cookie: withTools, dest: "document", strip: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := envRequest(tc.method, tc.path, tc.cookie)
			req.Header.Set("Accept-Encoding", "gzip, br")
			if tc.dest != "" {
				navigate(req, tc.dest)
				if tc.mode != "" {
					req.Header.Set("Sec-Fetch-Mode", tc.mode)
				}
			}
			rec := serveEnv(p, req)
			body := rec.Body.String()
			seen, ok := log.header(tc.path)
			if !ok {
				t.Fatal("upstream never saw the request")
			}
			if tc.inject {
				if rec.Code != http.StatusOK {
					t.Fatalf("code = %d", rec.Code)
				}
				want := `<!DOCTYPE html><html lang="en"><head>` + tag + `<title>t</title>`
				if !strings.HasPrefix(body, want) {
					t.Fatalf("body = %q, want prefix %q", body, want)
				}
				if strings.Count(body, "data-naoki-agent") != 1 {
					t.Fatalf("tag injected %d times", strings.Count(body, "data-naoki-agent"))
				}
				if rec.Header().Get("Content-Length") != "" || rec.Header().Get("ETag") != "" {
					t.Fatalf("Content-Length/ETag must be dropped: %v", rec.Header())
				}
				if seen.Get("Accept-Encoding") != "" || seen.Get("If-None-Match") != "" {
					t.Fatalf("qualifying request must reach upstream without Accept-Encoding/conditionals: %v", seen)
				}
				return
			}
			if strings.Contains(body, "data-naoki-agent") {
				t.Fatalf("must not inject: %q", body)
			}
			if stripped := seen.Get("Accept-Encoding") == ""; stripped != tc.strip {
				t.Fatalf("Accept-Encoding stripped = %v, want %v", stripped, tc.strip)
			}
			if tc.path == "/page" && rec.Header().Get("ETag") == "" {
				t.Fatal("non-qualifying response must keep its ETag")
			}
		})
	}
}

// An upstream that compresses anyway is passed through byte-for-byte: the
// proxy never splices into an encoded body.
func TestPreviewAgent_gzipUpstreamIsUntouched(t *testing.T) {
	log := &upstreamLog{}
	up := newAgentUpstream(t, log)
	p := newAgentTestProxy(t, up.Listener.Addr().String())
	rec := serveEnv(p, navigate(envRequest(http.MethodGet, "/gzip", mintTestSession(t, p, true)), "iframe"))
	if seen, _ := log.header("/gzip"); seen.Get("Accept-Encoding") != "" {
		t.Fatalf("Accept-Encoding reached upstream: %q", seen.Get("Accept-Encoding"))
	}
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("Content-Encoding = %q", rec.Header().Get("Content-Encoding"))
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != testPage {
		t.Fatalf("decoded body = %q", plain)
	}
}

// Through a real server pair: the head arrives one flush after the doctype and
// the tag still lands right after <head>, with the response streamed chunked.
func TestPreviewAgent_streamingHeadInLaterChunk(t *testing.T) {
	log := &upstreamLog{}
	up := newAgentUpstream(t, log)
	p := newAgentTestProxy(t, up.Listener.Addr().String())
	front := httptest.NewServer(p.Wrap(http.NotFoundHandler()))
	t.Cleanup(front.Close)

	req, _ := http.NewRequest(http.MethodGet, front.URL+"/stream", nil)
	req.Host = testRouteID + ".naoki.localhost:8080"
	req.AddCookie(&http.Cookie{Name: envshared.EnvironmentAccessCookieName(), Value: mintTestSession(t, p, true)})
	req.Header.Set("Sec-Fetch-Dest", "iframe")
	req.Header.Set("Sec-Fetch-Mode", "navigate")
	res, err := front.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, _ := io.ReadAll(res.Body)
	want := "<!DOCTYPE html>\n<html><head>" + p.agent.Tag() + "<meta charset=\"utf-8\"></head><body>streamed</body></html>"
	if string(body) != want {
		t.Fatalf("body = %q\nwant %q", body, want)
	}
	if res.ContentLength != -1 || len(res.TransferEncoding) == 0 || res.TransferEncoding[0] != "chunked" {
		t.Fatalf("want chunked streaming, got ContentLength=%d TE=%v", res.ContentLength, res.TransferEncoding)
	}
}

// A WebSocket upgrade with navigation-looking headers is tunnelled untouched.
func TestPreviewAgent_websocketUpgradeUntouched(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept-Encoding") == "" {
			http.Error(w, "accept-encoding was stripped", http.StatusTeapot)
			return
		}
		conn, brw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = brw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nContent-Type: text/html\r\n\r\n")
		_ = brw.Flush()
		line, _ := brw.ReadString('\n')
		_, _ = brw.WriteString("<head>" + line)
		_ = brw.Flush()
	}))
	t.Cleanup(up.Close)
	p := newAgentTestProxy(t, up.Listener.Addr().String())
	front := httptest.NewServer(p.Wrap(http.NotFoundHandler()))
	t.Cleanup(front.Close)

	conn, err := net.Dial("tcp", front.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	cookie := envshared.EnvironmentAccessCookieName() + "=" + mintTestSession(t, p, true)
	_, _ = fmt.Fprintf(conn, "GET /ws HTTP/1.1\r\nHost: %s.naoki.localhost:8080\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n"+
		"Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-Fetch-Dest: document\r\nSec-Fetch-Mode: navigate\r\n"+
		"Accept-Encoding: gzip\r\nCookie: %s\r\n\r\n", testRouteID, cookie)
	br := bufio.NewReader(conn)
	res, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("code = %d", res.StatusCode)
	}
	_, _ = io.WriteString(conn, "ping\n")
	echo, _ := br.ReadString('\n')
	if echo != "<head>ping\n" {
		t.Fatalf("tunnel bytes = %q, want them untouched", echo)
	}
}

func TestPreviewAgent_scriptEndpoint(t *testing.T) {
	log := &upstreamLog{}
	up := newAgentUpstream(t, log)
	p := newAgentTestProxy(t, up.Listener.Addr().String())

	rec := serveEnv(p, envRequest(http.MethodGet, previewagent.ScriptPath+"?v="+p.agent.Version(), mintTestSession(t, p, true)))
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d body=%s", rec.Code, rec.Body.String())
	}
	h := rec.Header()
	if h.Get("Content-Type") != "text/javascript; charset=utf-8" || h.Get("Cache-Control") != "no-store" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("headers = %v", h)
	}
	// The session CORS origins and the preview-tools origins, merged in order.
	body := rec.Body.String()
	if !strings.Contains(body, `=["http://localhost:5173","https://app.example.com"]`) {
		t.Fatalf("origins literal missing: %s", body[:min(len(body), 2000)])
	}
	if !strings.Contains(body, `"`+p.agent.Version()+`"`) || strings.Contains(body, "__NAOKI_AGENT_VERSION__") || strings.Contains(body, "__NAOKI_ALLOWED_ORIGINS__") {
		t.Fatal("version placeholder not filled")
	}
	if _, hit := log.header(previewagent.ScriptPath); hit {
		t.Fatal("agent path must never reach the upstream")
	}

	head := serveEnv(p, envRequest(http.MethodHead, previewagent.ScriptPath, mintTestSession(t, p, true)))
	if head.Code != http.StatusOK || head.Body.Len() != 0 {
		t.Fatalf("HEAD code = %d len=%d", head.Code, head.Body.Len())
	}
	if rec := serveEnv(p, envRequest(http.MethodPost, previewagent.ScriptPath, mintTestSession(t, p, true))); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST code = %d", rec.Code)
	}
}

func TestPreviewAgent_scriptRequiresToolsSession(t *testing.T) {
	log := &upstreamLog{}
	up := newAgentUpstream(t, log)
	p := newAgentTestProxy(t, up.Listener.Addr().String())

	if rec := serveEnv(p, envRequest(http.MethodGet, previewagent.ScriptPath, "")); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no cookie: code = %d", rec.Code)
	}
	if rec := serveEnv(p, envRequest(http.MethodGet, previewagent.ScriptPath, mintTestSession(t, p, false))); rec.Code != http.StatusNotFound {
		t.Fatalf("session without tools: code = %d", rec.Code)
	}
	forged := flipToolsFlag(t, mintTestSession(t, p, false))
	rec := serveEnv(p, envRequest(http.MethodGet, previewagent.ScriptPath, forged))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("forged tools flag: code = %d", rec.Code)
	}
	// And the forged cookie does not unlock injection either.
	page := serveEnv(p, navigate(envRequest(http.MethodGet, "/page", forged), "iframe"))
	if strings.Contains(page.Body.String(), "data-naoki-agent") {
		t.Fatal("forged cookie injected the agent")
	}

	// RBAC: a valid tools session for an account without environment:read is a 404.
	denied := &Proxy{cfg: p.cfg, container: newRBACTestContainer(errForbiddenForTest), routing: p.routing, env: p.env, authProvider: p.authProvider, sessionTokens: p.sessionTokens, agent: p.agent}
	if rec := serveEnv(denied, envRequest(http.MethodGet, previewagent.ScriptPath, mintTestSession(t, p, true))); rec.Code != http.StatusNotFound {
		t.Fatalf("without environment:read: code = %d", rec.Code)
	}
}

// flipToolsFlag sets "tls":true in the payload and keeps the original MAC.
func flipToolsFlag(t *testing.T, tok string) string {
	t.Helper()
	encBody, mac, ok := strings.Cut(tok, ".")
	if !ok {
		t.Fatal("bad token")
	}
	raw, err := base64.RawURLEncoding.DecodeString(encBody)
	if err != nil {
		t.Fatal(err)
	}
	var w map[string]any
	if err := json.Unmarshal(raw, &w); err != nil {
		t.Fatal(err)
	}
	w["tls"] = true
	forged, _ := json.Marshal(w)
	return base64.RawURLEncoding.EncodeToString(forged) + "." + mac
}

func TestHandleSession_toolsOptInIsSigned(t *testing.T) {
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", Status: environment.StatusRunning}
	sibling := "01932f4a-bbbb-4bbb-8ccc-2b3c4d5e6f7a"
	p, err := NewProxy(
		ProxyConfig{EnvironmentDomain: "localhost"},
		newRBACTestContainer(nil),
		fakeRouting{row: row, endpoints: []environment.Endpoint{
			{ID: testRouteID, EnvironmentID: testEnvironmentID, ContainerName: "web", ContainerPort: 3000},
			{ID: sibling, EnvironmentID: testEnvironmentID, ContainerName: "api", ContainerPort: 3001},
		}},
		nil,
		fakeAuth{},
		"test-session-secret",
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		form  string
		tools bool
	}{
		{"access_token=tok", false},
		{"access_token=tok&tools=0", false},
		{"access_token=tok&tools=true", false},
		{"access_token=tok&tools=1", true},
		{"access_token=tok&tools=1&redirect=" + url.QueryEscape(envBootstrapSiblingsRedirect("/x")), true},
	} {
		req := httptest.NewRequest(http.MethodPost, "http://"+testRouteID+".naoki.localhost"+envshared.SessionPath, strings.NewReader(tc.form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		p.Wrap(http.NotFoundHandler()).ServeHTTP(rec, req)
		cookie := sessionCookieHeader(rec)
		if cookie == "" {
			t.Fatalf("%s: no cookie (code %d)", tc.form, rec.Code)
		}
		claims, err := p.sessionTokens.Verify(cookie)
		if err != nil {
			t.Fatal(err)
		}
		if claims.PreviewTools != tc.tools {
			t.Fatalf("%s: PreviewTools = %v, want %v", tc.form, claims.PreviewTools, tc.tools)
		}
		if strings.Contains(tc.form, "redirect=") {
			if !strings.Contains(rec.Body.String(), envshared.PublicHost(sibling, "localhost")) ||
				!strings.Contains(rec.Body.String(), `name="tools" value="1"`) {
				t.Fatalf("%s: sibling bootstrap must carry tools=1: %s", tc.form, rec.Body.String())
			}
		}
	}
}

func TestOpenEnvironment_carriesToolsOptIn(t *testing.T) {
	row := &environment.Environment{ID: testEnvironmentID, OrganizationID: "org-1", ProjectID: "prj-1", Status: environment.StatusRunning}
	endpoints := []environment.Endpoint{{ID: testRouteID, EnvironmentID: testEnvironmentID, ContainerName: "frontend", ContainerPort: 3000}}
	for _, tc := range []struct {
		form  string
		tools bool
	}{{"access_token=tok", false}, {"access_token=tok&tools=1", true}} {
		h := newOpenTestHandler(nil, row, endpoints)
		req := httptest.NewRequest(http.MethodPost, "/v1/environments/"+testEnvironmentID+"/open", strings.NewReader(tc.form))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.SetPathValue("environmentId", testEnvironmentID)
		rec := httptest.NewRecorder()
		openWithScope(h, rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("code = %d", rec.Code)
		}
		if got := strings.Contains(rec.Body.String(), `name="tools" value="1"`); got != tc.tools {
			t.Fatalf("%s: tools input present = %v", tc.form, got)
		}
	}
}
