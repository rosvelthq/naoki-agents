package environments

import (
	"net/http/httptest"
	"testing"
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
