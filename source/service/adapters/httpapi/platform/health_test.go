package platform

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandleHealth_default(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	handleHealth(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" {
		t.Fatalf("status = %v", body["status"])
	}
	if _, ok := body["signature"]; ok {
		t.Fatal("default healthz must not include signature")
	}
}

func TestHandleHealth_metaSignature_usesMetaSignatureField(t *testing.T) {
	// Relies on committed defaults (404) when zz_meta_signature_gen.go is absent.
	req := httptest.NewRequest(http.MethodGet, "/healthz?meta=signature", nil)
	rec := httptest.NewRecorder()
	handleHealth(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" {
		t.Fatalf("status = %v", body["status"])
	}
	if body["signature"] != float64(404) {
		t.Fatalf("signature = %v, want 404 (no gen meta signature in unit tests)", body["signature"])
	}
}
