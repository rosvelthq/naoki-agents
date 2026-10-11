package payload_test

import (
	"encoding/json"
	"testing"

	"naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/evaluation/library/payload"
)

func TestDecodePayload_OK(t *testing.T) {
	raw := []byte(`{"repository_id":"repo-1"}`)
	p, err := payload.DecodePayload(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.RepositoryID != "repo-1" {
		t.Fatalf("got %+v", p)
	}
}

func TestDecodePayload_roundTrip(t *testing.T) {
	in := payload.Payload{RepositoryID: "repo-1"}
	raw, err := payload.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := payload.DecodePayload(raw)
	if err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Fatalf("round trip: got %+v, want %+v", out, in)
	}
}

func TestDecodePayload_optionalFields(t *testing.T) {
	raw := []byte(`{
		"repository_id":"repo-1",
		"organization_id":"org-1",
		"project_id":"proj-1",
		"revision_id":"rev-1",
		"evaluation_id":"eval-1",
		"operation":"BUILD",
		"document_hash":"abc",
		"base_commit_sha":"sha",
		"config_hash":"cfg"
	}`)
	p, err := payload.DecodePayload(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.RepositoryID != "repo-1" || p.OrganizationID != "org-1" || p.ProjectID != "proj-1" ||
		p.RevisionID != "rev-1" || p.EvaluationID != "eval-1" || p.Operation != "BUILD" ||
		p.DocumentHash != "abc" || p.BaseCommitSHA != "sha" || p.ConfigHash != "cfg" {
		t.Fatalf("got %+v", p)
	}
}

func TestDecodePayload_invalidJSON(t *testing.T) {
	if _, err := payload.DecodePayload([]byte("not-json")); err == nil {
		t.Fatal("expected error")
	}
}

func TestDecodePayload_emptyRepositoryID(t *testing.T) {
	raw, err := json.Marshal(payload.Payload{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := payload.DecodePayload(raw); err == nil {
		t.Fatal("expected error")
	}
}
