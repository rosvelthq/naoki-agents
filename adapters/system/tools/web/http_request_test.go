package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHttpRequest_MissingMethod(t *testing.T) {
	res := httpRequest(map[string]interface{}{"url": "https://example.com"})
	if res.Success {
		t.Fatal("expected failure")
	}
}

func TestHttpRequest_MissingURL(t *testing.T) {
	res := httpRequest(map[string]interface{}{"method": "GET"})
	if res.Success {
		t.Fatal("expected failure")
	}
}

func TestHttpRequest_InvalidHeadersJSON(t *testing.T) {
	res := httpRequest(map[string]interface{}{
		"method":  "GET",
		"url":    "https://example.com",
		"headers": "not json",
	})
	if res.Success {
		t.Fatal("expected failure")
	}
}

func TestHttpRequest_BlockedInternal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	// Without allow_internal, request to localhost should be blocked
	res := httpRequest(map[string]interface{}{
		"method": "GET",
		"url":   server.URL,
	})
	if res.Success {
		t.Fatal("expected failure (internal blocked)")
	}
	if !strings.Contains(res.Output, "private") && !strings.Contains(res.Output, "localhost") {
		t.Errorf("expected message about private/localhost, got: %s", res.Output)
	}
}

func TestHttpRequest_SuccessWithAllowInternal(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	}))
	defer server.Close()
	res := httpRequest(map[string]interface{}{
		"method":         "GET",
		"url":            server.URL,
		"allow_internal": true,
	})
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}
	if !strings.Contains(res.Output, "200") {
		t.Errorf("expected status 200 in output: %s", res.Output)
	}
}
