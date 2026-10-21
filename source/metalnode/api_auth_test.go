package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"naokiagents/services/ecosystem"
)

func testAPIAuth(mode string) *nodeAPIAuth {
	if mode == "off" {
		return nil
	}
	return &nodeAPIAuth{mode: mode, tokens: []apiToken{
		{label: "stage", digest: sha256.Sum256([]byte("fake-stage-token"))},
		{label: "prod", digest: sha256.Sum256([]byte("fake-prod-token"))},
	}}
}

func TestAPIAuthModes(t *testing.T) {
	for _, mode := range []string{"off", "optional", "required"} {
		for _, header := range []string{"", "Bearer wrong", "Bearer fake-stage-token", "Bearer fake-prod-token"} {
			for _, path := range []string{"/v1/projects/missing/environments", "/healthz", "/v1/projects/missing/environments/web/pty"} {
				t.Run(mode+"/"+header+path, func(t *testing.T) {
					req := httptest.NewRequest(http.MethodGet, path, nil)
					if header != "" {
						req.Header.Set("Authorization", header)
					}
					if strings.HasSuffix(path, "/pty") {
						req.Header.Set("Connection", "Upgrade")
						req.Header.Set("Upgrade", "websocket")
					}
					rec := httptest.NewRecorder()
					testAPIAuth(mode).wrap((&server{}).apiRoutes()).ServeHTTP(rec, req)
					want := http.StatusNotFound
					if path == "/healthz" {
						want = http.StatusOK
					} else if mode != "off" && (header == "Bearer wrong" || (mode == "required" && header == "")) {
						want = http.StatusUnauthorized
					}
					if rec.Code != want {
						t.Fatalf("status=%d body=%s want=%d", rec.Code, rec.Body, want)
					}
					if want == http.StatusUnauthorized {
						var wire ecosystem.WireError
						if err := json.Unmarshal(rec.Body.Bytes(), &wire); err != nil {
							t.Fatal(err)
						}
						if wire.Code != ecosystem.CodeUnauthenticated || rec.Header().Get("WWW-Authenticate") != "Bearer" {
							t.Fatalf("bad auth response: %s", rec.Body)
						}
					}
				})
			}
		}
	}
}

func TestAPIAuthWebSocketUpgrade(t *testing.T) {
	pod := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		kind, payload, err := conn.ReadMessage()
		if err == nil {
			_ = conn.WriteMessage(kind, payload)
		}
	}))
	defer pod.Close()
	host, rawPort, _ := net.SplitHostPort(strings.TrimPrefix(pod.URL, "http://"))
	port, _ := strconv.Atoi(rawPort)
	node := &server{terminalPodPort: port, projects: map[string]*project{"p": {vms: map[string]*vm{"web": {name: "web", podIP: host}}}}}
	for _, mode := range []string{"off", "optional", "required"} {
		for _, header := range []string{"", "Bearer wrong", "Bearer fake-stage-token"} {
			t.Run(mode+"/"+header, func(t *testing.T) {
				srv := httptest.NewServer(testAPIAuth(mode).wrap(node.apiRoutes()))
				defer srv.Close()
				headers := http.Header{}
				if header != "" {
					headers.Set("Authorization", header)
				}
				conn, resp, err := (&websocket.Dialer{HandshakeTimeout: time.Second}).Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/projects/p/environments/web/pty", headers)
				if resp != nil {
					defer resp.Body.Close()
				}
				denied := mode != "off" && (header == "Bearer wrong" || (header == "" && mode == "required"))
				if denied {
					if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
						t.Fatalf("upgrade=%v resp=%v", err, resp)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				defer conn.Close()
				if err := conn.WriteMessage(websocket.BinaryMessage, []byte("hello")); err != nil {
					t.Fatal(err)
				}
				_ = conn.SetReadDeadline(time.Now().Add(time.Second))
				_, payload, err := conn.ReadMessage()
				if err != nil || string(payload) != "hello" {
					t.Fatalf("echo=%q err=%v", payload, err)
				}
			})
		}
	}
}

func TestAPIAuthRejectsMalformedPresentHeaders(t *testing.T) {
	for _, values := range [][]string{{""}, {"Basic fake-stage-token"}, {"Bearer"}, {"Bearer fake-stage-token extra"}, {"Bearer fake-stage-token", "Bearer fake-prod-token"}} {
		req := httptest.NewRequest("GET", "/v1/projects/missing/environments", nil)
		req.Header["Authorization"] = values
		rec := httptest.NewRecorder()
		testAPIAuth("optional").wrap((&server{}).apiRoutes()).ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("headers=%q status=%d", values, rec.Code)
		}
	}
	// The exemption is exactly GET /healthz, not HEAD or another method.
	req := httptest.NewRequest("HEAD", "/healthz", nil)
	rec := httptest.NewRecorder()
	testAPIAuth("required").wrap((&server{}).apiRoutes()).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("HEAD status=%d", rec.Code)
	}
}

func TestAPIAuthLogsLabelsAndLimitsUnauthenticatedCallers(t *testing.T) {
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(previous)
	previousSlog := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(previousSlog)
	auth := testAPIAuth("optional")
	handler := auth.wrap((&server{}).apiRoutes())
	send := func(path, addr, header string) {
		req := httptest.NewRequest("GET", path, nil)
		req.RemoteAddr = addr
		req.Header.Set("X-Forwarded-For", "untrusted")
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		handler.ServeHTTP(httptest.NewRecorder(), req)
	}
	send("/v1/projects/a/environments", "192.0.2.1:10", "")
	send("/v1/projects/b/environments", "192.0.2.1:20", "")
	if strings.Count(logs.String(), "unauthenticated caller") != 1 {
		t.Fatalf("logs=%s", &logs)
	}
	send("/v1/projects/a/environments", "192.0.2.2:10", "")
	send("/v1/projects/a/environments/web/pty", "192.0.2.1:10", "")
	if strings.Count(logs.String(), "unauthenticated caller") != 3 {
		t.Fatalf("logs=%s", &logs)
	}
	for range 2 {
		send("/v1/projects/a/environments", "192.0.2.1:10", "Bearer fake-prod-token")
	}
	if strings.Count(logs.String(), "msg=\"api auth: authenticated caller\"") != 1 || !strings.Contains(logs.String(), "label=prod") {
		t.Fatalf("logs=%s", &logs)
	}
	send("/v1/projects/a/environments", "192.0.2.1:10", "Bearer fake-stage-token")
	send("/v1/projects/a/environments", "192.0.2.1:10", "Bearer fake-wrong-token")
	for _, secret := range []string{"fake-prod-token", "fake-stage-token", "fake-wrong-token", "untrusted"} {
		if strings.Contains(logs.String(), secret) {
			t.Fatalf("secret or forwarded IP logged: %s", &logs)
		}
	}
	now := time.Now()
	key := apiAuthLogKey{route: "route", ip: "192.0.2.3"}
	if !auth.shouldLog(key, now) || auth.shouldLog(key, now.Add(time.Hour-time.Nanosecond)) || !auth.shouldLog(key, now.Add(time.Hour)) {
		t.Fatal("hourly suppression failed")
	}
}

type apiAuthFileInfo struct {
	os.FileInfo
	mode os.FileMode
	uid  uint32
}

func (i apiAuthFileInfo) Mode() os.FileMode { return i.mode }
func (i apiAuthFileInfo) Sys() any          { return &syscall.Stat_t{Uid: i.uid} }

func TestAPITokensFile(t *testing.T) {
	tokens, err := parseAPITokens(strings.NewReader("# fake fixtures\n\nstage:fake-stage-token\nprod:fake-prod-token\n"))
	if err != nil || len(tokens) != 2 || tokens[1].label != "prod" || tokens[1].digest != sha256.Sum256([]byte("fake-prod-token")) {
		t.Fatalf("parsed=%v err=%v", tokens, err)
	}
	for _, text := range []string{"", "# comment", "fake-malformed-token", "stage:", ":fake-token", "stage:fake token", strings.Repeat("x", 70000)} {
		_, err := parseAPITokens(strings.NewReader(text))
		if err == nil || strings.Contains(err.Error(), "fake-malformed-token") {
			t.Fatalf("bad parse error=%v", err)
		}
	}
	for _, tc := range []struct {
		mode  os.FileMode
		uid   uint32
		valid bool
	}{
		{0600, 0, true}, {0400, 0, true}, {0640, 0, false}, {0604, 0, false}, {0644, 0, false}, {0600, 501, false}, {os.ModeDir | 0600, 0, false},
	} {
		err := validateAPITokensFile(apiAuthFileInfo{mode: tc.mode, uid: tc.uid})
		if (err == nil) != tc.valid {
			t.Fatalf("mode=%o uid=%d err=%v", tc.mode, tc.uid, err)
		}
	}
}

func TestAPIAuthMisconfigurationFailsOpenOnlyWhenOptional(t *testing.T) {
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(previous)
	file := filepath.Join(t.TempDir(), "fake-tokens")
	if err := os.WriteFile(file, []byte("stage:fake-stage-token\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"optional", "required"} {
		for _, perm := range []os.FileMode{0640, 0604, 0644} {
			if err := os.Chmod(file, perm); err != nil {
				t.Fatal(err)
			}
			t.Setenv("NAOKI_NODE_API_AUTH", mode)
			t.Setenv("NAOKI_NODE_API_TOKENS_FILE", file)
			rec := httptest.NewRecorder()
			(&server{}).routes().ServeHTTP(rec, httptest.NewRequest("GET", "/v1/projects/missing/environments", nil))
			// optional fails open; required fails closed.
			want := http.StatusNotFound
			if mode == "required" {
				want = http.StatusUnauthorized
			}
			if rec.Code != want {
				t.Fatalf("mode %s perm %04o: status=%d want %d", mode, perm, rec.Code, want)
			}
			health := httptest.NewRecorder()
			(&server{}).routes().ServeHTTP(health, httptest.NewRequest("GET", "/healthz", nil))
			if health.Code != http.StatusOK {
				t.Fatalf("healthz must stay open: %d", health.Code)
			}
		}
		if got := loadNodeAPIAuth(mode, file+"-missing"); (got != nil) != (mode == "required") {
			t.Fatalf("missing file in mode %s: %v", mode, got)
		}
	}
	if loadNodeAPIAuth("off", file) != nil || loadNodeAPIAuth("", file) != nil {
		t.Fatal("unexpected auth enabled")
	}
	if loadNodeAPIAuth("requried", file) == nil {
		t.Fatal("a misspelled mode must fail closed")
	}
	if !strings.Contains(logs.String(), "group/world readable") || !strings.Contains(logs.String(), "DISABLED (behaving as off)") ||
		!strings.Contains(logs.String(), "REJECTING ALL API REQUESTS") || strings.Contains(logs.String(), "fake-stage-token") {
		t.Fatalf("logs=%s", &logs)
	}
	if err := os.Chmod(file, 0600); err != nil {
		t.Fatal(err)
	}
	tokens, err := readAPITokensFile(file)
	if os.Getuid() == 0 {
		if err != nil || len(tokens) != 1 || loadNodeAPIAuth("required", file) == nil {
			t.Fatalf("root file: %v", err)
		}
	} else if err == nil || !strings.Contains(err.Error(), "root-owned") {
		t.Fatalf("non-root file: %v", err)
	}
}
