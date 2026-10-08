package previewagent

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	testDevOrigin = "http://localhost:5173"
	testAppOrigin = "https://app.example.com"
)

func mustNew(t *testing.T, origins []string) *Agent {
	t.Helper()
	a, err := New(origins)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestNew_rendersOriginsAndVersion(t *testing.T) {
	a := mustNew(t, []string{testDevOrigin, testAppOrigin})
	script := string(a.script)
	if !strings.Contains(script, `=["http://localhost:5173","https://app.example.com"]`) {
		t.Fatalf("origins literal missing: %s", script[:min(len(script), 2000)])
	}
	if len(a.Version()) != 12 || !strings.Contains(script, `"`+a.Version()+`"`) {
		t.Fatalf("version %q not filled in", a.Version())
	}
	if strings.Contains(script, versionPlaceholder) || strings.Contains(script, originsPlaceholder) {
		t.Fatal("placeholder left in the rendered script")
	}
	if want := `<script src="/_naoki/agent.js?v=` + a.Version() + `" data-naoki-agent defer></script>`; a.Tag() != want {
		t.Fatalf("tag = %q, want %q", a.Tag(), want)
	}
	if other := mustNew(t, []string{testAppOrigin}); other.Version() == a.Version() {
		t.Fatal("version must change with the embedded origins")
	}
	if empty := mustNew(t, nil); !strings.Contains(string(empty.script), "=[]") {
		t.Fatal("nil origins must render an empty array")
	}
}

func TestNew_rejectsBundleWithoutPlaceholders(t *testing.T) {
	if _, err := render([]byte(`console.log("x")`), nil); err == nil {
		t.Fatal("render accepted a bundle without placeholders")
	}
}

// json.Marshal's HTML escaping keeps a hostile origin from closing the script.
func TestNew_originLiteralCannotBreakOut(t *testing.T) {
	a := mustNew(t, []string{"https://x</script><script>alert(1)//"})
	if bytes.Contains(a.script, []byte("x</script>")) || !bytes.Contains(a.script, []byte(`x\u003c/script\u003e`)) {
		t.Fatal("origin literal broke out of the script")
	}
}

func TestMergeOrigins(t *testing.T) {
	got := MergeOrigins([]string{" http://localhost:5173 ", "", testAppOrigin}, nil, []string{testAppOrigin, "https://b.example"})
	want := []string{testDevOrigin, testAppOrigin, "https://b.example"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("MergeOrigins = %v, want %v", got, want)
	}
	if got := MergeOrigins(); got == nil || len(got) != 0 {
		t.Fatalf("MergeOrigins() = %#v, want empty non-nil", got)
	}
}

func TestServeScript(t *testing.T) {
	a := mustNew(t, []string{testAppOrigin})

	rec := httptest.NewRecorder()
	a.ServeScript(rec, httptest.NewRequest(http.MethodGet, ScriptPath+"?v="+a.Version(), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d", rec.Code)
	}
	h := rec.Header()
	if h.Get("Content-Type") != "text/javascript; charset=utf-8" || h.Get("Cache-Control") != "no-store" ||
		h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cross-Origin-Resource-Policy") != "same-origin" {
		t.Fatalf("headers = %v", h)
	}
	if !bytes.Equal(rec.Body.Bytes(), a.script) {
		t.Fatal("body is not the rendered script")
	}

	head := httptest.NewRecorder()
	a.ServeScript(head, httptest.NewRequest(http.MethodHead, ScriptPath, nil))
	if head.Code != http.StatusOK || head.Body.Len() != 0 {
		t.Fatalf("HEAD code = %d len=%d", head.Code, head.Body.Len())
	}

	post := httptest.NewRecorder()
	a.ServeScript(post, httptest.NewRequest(http.MethodPost, ScriptPath, nil))
	if post.Code != http.StatusMethodNotAllowed || post.Header().Get("Allow") != "GET, HEAD" {
		t.Fatalf("POST code = %d allow=%q", post.Code, post.Header().Get("Allow"))
	}
}

// The agent's security rules, checked on the TypeScript it is built from and
// on the bundle the binary embeds.
func TestScriptSecurityInvariants(t *testing.T) {
	agentSrc := readFile(t, "web/src/agent.ts")
	protocolSrc := readFile(t, "web/src/protocol.ts")
	banned := []string{"eval(", "new Function", "Function(", `"*"`, `'*'`, "document.cookie", "localStorage", "indexedDB", "innerHTML"}
	for name, src := range map[string]string{"agent.ts": agentSrc, "protocol.ts": protocolSrc, "dist/agent.min.js": string(bundle)} {
		for _, b := range banned {
			if strings.Contains(src, b) {
				t.Errorf("%s must not contain %q", name, b)
			}
		}
		if name != "protocol.ts" {
			if n := strings.Count(src, ".postMessage("); n != 1 {
				t.Errorf("%s: postMessage call sites = %d, want exactly the one that names postOrigin", name, n)
			}
		}
	}
	for _, required := range []string{
		"event.source !== window.parent",
		"if (!isAllowedOrigin(event.origin)) return;",
		"else if (event.origin !== postOrigin) return;",
		"window.parent.postMessage(msg, postOrigin)",
		"if (msg.type === 'hello') consoleOpen = true;",
		"else if (!consoleOpen) return;",
		"d.naoki !== PROTOCOL_VERSION",
		"d.id.length > ID_MAX",
		"clip((el.textContent || '').trim(), TEXT_MAX)",
		"html.length > SNIPPET_MAX",
		"if (!window.__naokiAgent) install();",
		"const TOOLBAR_KEY = '__naoki_toolbar';",
		"sessionStorage.getItem(TOOLBAR_KEY)",
		"sessionStorage.setItem(TOOLBAR_KEY",
	} {
		if !strings.Contains(agentSrc, required) {
			t.Errorf("agent.ts lost %q", required)
		}
	}
	for _, required := range []string{
		"export const PROTOCOL_VERSION = 1;",
		"export const TEXT_MAX = 80;",
		"export const SNIPPET_MAX = 200;",
	} {
		if !strings.Contains(protocolSrc, required) {
			t.Errorf("protocol.ts lost %q", required)
		}
	}
	if !bytes.Contains(bundle, []byte(`"use strict";`)) {
		t.Error("bundle must run in strict mode (web/tsconfig.json alwaysStrict)")
	}
}

// The protocol and its security rules, exercised on the rendered bundle in a
// fake DOM (testdata/agent_harness.js). Skipped where node is not installed;
// TestScriptSecurityInvariants still guards the sources and the bundle then.
func TestProtocolInNode(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not on PATH")
	}
	a := mustNew(t, []string{testDevOrigin, testAppOrigin})
	script := filepath.Join(t.TempDir(), "agent.js")
	if err := os.WriteFile(script, a.script, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, filepath.Join("testdata", "agent_harness.js"), script).CombinedOutput()
	if err != nil {
		t.Fatalf("agent harness failed: %v\n%s", err, out)
	}
	t.Logf("%s", out)
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
