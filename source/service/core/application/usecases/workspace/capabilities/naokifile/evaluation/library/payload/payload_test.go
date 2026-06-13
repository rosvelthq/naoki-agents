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
