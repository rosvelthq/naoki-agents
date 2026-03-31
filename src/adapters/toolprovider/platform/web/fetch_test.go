package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFetchHandler_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<!DOCTYPE html><html><body><article><h1>Hello</h1><p>World</p></article></body></html>`))
	}))
	defer srv.Close()

	handler := NewFetchHandler()
	args, _ := json.Marshal(fetchArgs{URL: srv.URL})
	result, err := handler(context.Background(), args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == "" {
		t.Error("expected non-empty output")
	}
}

func TestFetchHandler_EmptyURL(t *testing.T) {
	handler := NewFetchHandler()
	args := json.RawMessage(`{}`)
	_, err := handler(context.Background(), args)
	if err == nil {
		t.Fatal("expected error for empty URL")
	}
}

func TestFetchHandler_InvalidScheme(t *testing.T) {
	handler := NewFetchHandler()
	args := json.RawMessage(`{"url": "file:///etc/passwd"}`)
	_, err := handler(context.Background(), args)
	if err == nil {
		t.Fatal("expected error for non-http scheme")
	}
}

func TestFetchHandler_Truncation(t *testing.T) {
	longText := strings.Repeat("x", 200)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte(longText))
	}))
	defer srv.Close()

	handler := NewFetchHandler()
	args, _ := json.Marshal(fetchArgs{URL: srv.URL, MaxChars: 50})
	result, err := handler(context.Background(), args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(result, "truncated") {
		t.Errorf("expected truncated output, got: %s", result)
	}
}

func TestFetchHandler_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	handler := NewFetchHandler()
	args, _ := json.Marshal(fetchArgs{URL: srv.URL})
	_, err := handler(context.Background(), args)
	if err == nil {
		t.Fatal("expected error for 404")
	}
}
