package platform

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/internal/buildmeta"
)

func TestHandleHealth_default(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	handleHealth(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" {
		t.Fatalf("status = %q", body["status"])
	}
	if _, ok := body["signature"]; ok {
		t.Fatal("default healthz must not include signature")
	}
}

func TestHandleHealth_metaSignature(t *testing.T) {
	buildmeta.BuiltAt = "2026-09-07T12:00:00Z"
	buildmeta.CommitHead = "abc123"
	buildmeta.BranchHead = "dev"
	buildmeta.Author = "Minor"
	buildmeta.Origin = "GHA"
	buildmeta.DirtyWorktree = "false"

	req := httptest.NewRequest(http.MethodGet, "/healthz?meta=signature", nil)
	rec := httptest.NewRecorder()
	handleHealth(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var body map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" {
		t.Fatalf("status = %q", body["status"])
	}
	if body["signature"] == "" {
		t.Fatal("expected signature")
	}
	plain, err := buildmeta.Open(body["signature"])
	if err != nil {
		t.Fatal(err)
	}
	var meta buildmeta.Meta
	if err := json.Unmarshal(plain, &meta); err != nil {
		t.Fatal(err)
	}
	if meta.CommitHead != "abc123" || meta.Origin != "GHA" {
		t.Fatalf("unexpected meta: %+v", meta)
	}
}
