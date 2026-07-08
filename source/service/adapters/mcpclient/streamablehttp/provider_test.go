package streamablehttp

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/core/ports/output"
)

func TestIsDeniedIP(t *testing.T) {
	cases := []struct {
		ip     string
		denied bool
	}{
		{"127.0.0.1", true},
		{"10.0.0.5", true},
		{"192.168.1.1", true},
		{"172.16.0.1", true},
		{"169.254.169.254", true}, // cloud metadata
		{"::1", true},
		{"fc00::1", true}, // ULA (private)
		{"8.8.8.8", false},
		{"1.1.1.1", false},
		{"93.184.216.34", false}, // example.com
	}
	for _, c := range cases {
		ip := net.ParseIP(c.ip)
		if ip == nil {
			t.Fatalf("bad test ip %q", c.ip)
		}
		if got := isDeniedIP(ip); got != c.denied {
			t.Errorf("isDeniedIP(%s) = %v, want %v", c.ip, got, c.denied)
		}
	}
}

func TestHeaderRoundTripperInjects(t *testing.T) {
	var gotAuth, gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotKey = r.Header.Get("X-Api-Key")
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := &http.Client{Transport: &headerRoundTripper{
		headers: map[string]string{"Authorization": "Bearer tok", "X-Api-Key": "k"},
		base:    http.DefaultTransport,
	}}
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	resp.Body.Close()
	if gotAuth != "Bearer tok" || gotKey != "k" {
		t.Fatalf("headers not injected: auth=%q key=%q", gotAuth, gotKey)
	}
}

func TestConnectRejectsNonHTTPS(t *testing.T) {
	p := New(false)
	if _, err := p.connect(t.Context(), output.MCPServerEndpoint{Name: "x", URL: "http://example.com/"}); err == nil {
		t.Fatal("expected non-https to be rejected")
	}
}

func TestSanitizeErrOmitsHeaders(t *testing.T) {
	ep := output.MCPServerEndpoint{Name: "srv", URL: "https://mcp.example.com/path", Headers: map[string]string{"Authorization": "Bearer super-secret"}}
	err := sanitizeErr(ep, "call tool", errString("boom\nsecret-detail"))
	msg := err.Error()
	if wantAbsent := "super-secret"; contains(msg, wantAbsent) {
		t.Fatalf("sanitized error leaked header: %q", msg)
	}
	if !contains(msg, "mcp.example.com") || !contains(msg, "srv") {
		t.Fatalf("sanitized error missing host/name: %q", msg)
	}
	if contains(msg, "secret-detail") {
		t.Fatalf("sanitized error should keep only first line: %q", msg)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (indexOf(s, sub) >= 0)
}
func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
