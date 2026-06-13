package payload_test

import (
	"encoding/json"
	"testing"

	"naokiagents/service/core/application/usecases/vcs/capabilities/repositoryinitialization/library/payload"
)

func TestDecodePayload_OK(t *testing.T) {
	raw := []byte(`{
		"installation_id":"inst-1",
		"template_id":"tmpl-1",
		"repository_name":"my-repo",
		"description":"desc",
		"private":true,
		"project_id":"prj-1",
		"user_id":"usr-1"
	}`)
	p, err := payload.DecodePayload(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.InstallationID != "inst-1" || p.TemplateID != "tmpl-1" || p.RepositoryName != "my-repo" {
		t.Fatalf("got %+v", p)
	}
	if !p.Private || p.Description != "desc" || p.ProjectID != "prj-1" || p.UserID != "usr-1" {
		t.Fatalf("got %+v", p)
	}
}

func TestDecodePayload_roundTrip(t *testing.T) {
	in := payload.Payload{
		InstallationID: "inst-1",
		TemplateID:     "tmpl-1",
		RepositoryName: "my-repo",
		Description:    "desc",
		Private:        true,
		ProjectID:      "prj-1",
		UserID:         "usr-1",
	}
	raw, err := json.Marshal(in)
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

func TestDecodePayload_invalidJSON(t *testing.T) {
	if _, err := payload.DecodePayload([]byte("not-json")); err == nil {
		t.Fatal("expected error")
	}
}
