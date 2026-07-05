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

func TestApplyTransparentForwardHeaders(t *testing.T) {
	in := httptest.NewRequest(http.MethodPost, "https://10001--id.environments.localhost:8080/", nil)
	in.Host = "10001--id.environments.localhost:8080"
	in.Header.Set("Origin", "https://10001--id.environments.localhost:8080")
	out := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:10001/", nil)
	applyTransparentForwardHeaders(in, out)
	if out.Host != in.Host {
		t.Fatalf("Host = %q, want %q", out.Host, in.Host)
	}
	if out.Header.Get("X-Forwarded-Host") != in.Host {
		t.Fatalf("X-Forwarded-Host = %q", out.Header.Get("X-Forwarded-Host"))
	}
	if out.Header.Get("X-Forwarded-Proto") != "https" {
		t.Fatalf("X-Forwarded-Proto = %q", out.Header.Get("X-Forwarded-Proto"))
	}
	if out.Header.Get("Origin") != in.Header.Get("Origin") {
		t.Fatalf("Origin = %q, want %q", out.Header.Get("Origin"), in.Header.Get("Origin"))
	}
}
