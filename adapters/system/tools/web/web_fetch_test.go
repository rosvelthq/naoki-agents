package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWebFetch_InvalidURL(t *testing.T) {
	res := webFetch(map[string]interface{}{"url": "not-a-url"})
	if res.Success {
		t.Fatal("expected failure")
	}
}

func TestWebFetch_InvalidScheme(t *testing.T) {
	res := webFetch(map[string]interface{}{"url": "file:///etc/passwd"})
	if res.Success {
		t.Fatal("expected failure")
	}
}

func TestWebFetch_EmptyURL(t *testing.T) {
	res := webFetch(map[string]interface{}{})
	if res.Success {
		t.Fatal("expected failure")
	}
}

func TestWebFetch_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<!DOCTYPE html><html><body><article><h1>Hello</h1><p>World</p></article></body></html>`))
	}))
	defer server.Close()

	res := webFetch(map[string]interface{}{"url": server.URL})
	if !res.Success {
		t.Fatalf("web_fetch failed: %s", res.Output)
	}
	if res.Output == "" {
		t.Error("expected non-empty output")
	}
}
