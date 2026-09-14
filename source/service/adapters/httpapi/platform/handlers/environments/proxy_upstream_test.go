package environments

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsWebSocketUpgrade(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	if !isWebSocketUpgrade(req) {
		t.Fatal("expected websocket upgrade")
	}
	req.Header.Del("Upgrade")
	if isWebSocketUpgrade(req) {
		t.Fatal("expected false without Upgrade header")
	}
}

func TestApplyEdgeForwardHeaders(t *testing.T) {
	in := httptest.NewRequest(http.MethodPost, "https://10001--id.naoki.localhost:8080/", nil)
	in.Host = "10001--id.naoki.localhost:8080"
	in.Header.Set("Origin", "https://10001--id.naoki.localhost:8080")
	out := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:10001/", nil)
	applyEdgeForwardHeaders(in, out)

	// The upstream must see a trusted localhost same-origin request (matching the
	// container listen port) so framework dev guards accept it without config edits.
	if out.Host != "localhost:10001" {
		t.Fatalf("Host = %q, want localhost:10001", out.Host)
	}
	if got := out.Header.Get("Origin"); got != "http://localhost:10001" {
		t.Fatalf("Origin = %q, want http://localhost:10001", got)
	}
	// The real public identity survives in X-Forwarded-* for apps that opt to read it.
	if out.Header.Get("X-Forwarded-Host") != in.Host {
		t.Fatalf("X-Forwarded-Host = %q, want %q", out.Header.Get("X-Forwarded-Host"), in.Host)
	}
	if out.Header.Get("X-Forwarded-Proto") != "https" {
		t.Fatalf("X-Forwarded-Proto = %q", out.Header.Get("X-Forwarded-Proto"))
	}
}

func TestPrefersHTML(t *testing.T) {
	htmlReq := httptest.NewRequest(http.MethodGet, "/", nil)
	htmlReq.Header.Set("Accept", "text/html,application/xhtml+xml")
	if !prefersHTML(htmlReq) {
		t.Fatal("expected HTML navigation")
	}
	jsonReq := httptest.NewRequest(http.MethodGet, "/api", nil)
	jsonReq.Header.Set("Accept", "application/json")
	if prefersHTML(jsonReq) {
		t.Fatal("JSON fetch must keep plain 502")
	}
	bareGet := httptest.NewRequest(http.MethodGet, "/", nil)
	if !prefersHTML(bareGet) {
		t.Fatal("bare GET should treat as document")
	}
}
