package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/services/ecosystem"
)

func TestAdmissionErrorCodes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
		code   ecosystem.Code
	}{
		{"capacity", exhausted("memory budget"), http.StatusServiceUnavailable, ecosystem.CodeExhausted},
		{"wrapped capacity", fmt.Errorf("reserve: %w", exhausted("VM limit")), http.StatusServiceUnavailable, ecosystem.CodeExhausted},
		// A digest the registry no longer has is not capacity: retrying cannot help.
		{"missing image", errors.New("GET https://registry/v2/repo/manifests/sha256:e467: MANIFEST_UNKNOWN"), http.StatusBadGateway, ecosystem.CodeInternal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			writeAdmissionErr(rec, tc.err)
			var body struct {
				Code ecosystem.Code `json:"code"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if rec.Code != tc.status || body.Code != tc.code {
				t.Fatalf("status=%d code=%s, want %d %s", rec.Code, body.Code, tc.status, tc.code)
			}
		})
	}
}
