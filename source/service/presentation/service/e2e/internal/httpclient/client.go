//go:build integration

// Package httpclient provides shared HTTP helpers for e2e tests (JSON, auth, org header).
package httpclient

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

// JSONRequest performs an HTTP request with JSON body (when non-nil), Bearer token, and org header when set.
func JSONRequest(t *testing.T, method, urlStr string, body io.Reader, token, orgID string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, urlStr, body)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if orgID != "" {
		req.Header.Set("X-Organization-Id", orgID)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// ReadBody reads and closes the response body.
func ReadBody(t *testing.T, res *http.Response) []byte {
	t.Helper()
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// DecodeJSON unmarshals JSON into T, failing the test on error.
func DecodeJSON[T any](t *testing.T, data []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	return v
}
