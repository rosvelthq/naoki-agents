package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPRequestHandler_MissingMethod(t *testing.T) {
	handler := NewHTTPRequestHandler()
	args := json.RawMessage(`{"url": "https://example.com"}`)
	_, err := handler(context.Background(), args)
	if err == nil {
		t.Fatal("expected error for missing method")
	}
}

func TestHTTPRequestHandler_MissingURL(t *testing.T) {
	handler := NewHTTPRequestHandler()
	args := json.RawMessage(`{"method": "GET"}`)
	_, err := handler(context.Background(), args)
	if err == nil {
		t.Fatal("expected error for missing URL")
	}
}

func TestHTTPRequestHandler_InvalidHeaders(t *testing.T) {
	handler := NewHTTPRequestHandler()
	args := json.RawMessage(`{"method": "GET", "url": "https://example.com", "headers": "not json"}`)
	_, err := handler(context.Background(), args)
	if err == nil {
		t.Fatal("expected error for invalid headers JSON")
	}
}

func TestHTTPRequestHandler_BlockedInternal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	handler := NewHTTPRequestHandler()
	args, _ := json.Marshal(httpRequestArgs{Method: "GET", URL: srv.URL})
	_, err := handler(context.Background(), args)
	if err == nil {
		t.Fatal("expected error for internal request")
	}
	if !strings.Contains(err.Error(), "private") && !strings.Contains(err.Error(), "localhost") {
		t.Errorf("expected message about private/localhost, got: %s", err.Error())
	}
}

func TestHTTPRequestHandler_AllowInternal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))
	defer srv.Close()

	handler := NewHTTPRequestHandler()
	args, _ := json.Marshal(httpRequestArgs{Method: "GET", URL: srv.URL, AllowInternal: true})
	result, err := handler(context.Background(), args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(result, "200") {
		t.Errorf("expected status 200 in output: %s", result)
	}
}

func TestHTTPRequestHandler_PostWithBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("expected Content-Type application/json, got %s", r.Header.Get("Content-Type"))
		}
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"id": 1}`))
	}))
	defer srv.Close()

	handler := NewHTTPRequestHandler()
	args, _ := json.Marshal(httpRequestArgs{
		Method:        "POST",
		URL:           srv.URL,
		Body:          `{"name": "test"}`,
		Headers:       `{"Content-Type": "application/json"}`,
		AllowInternal: true,
	})
	result, err := handler(context.Background(), args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(result, "201") {
		t.Errorf("expected status 201 in output: %s", result)
	}
}
