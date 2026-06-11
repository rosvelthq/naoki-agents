package dependencyhint_test

import (
	"encoding/json"
	"testing"

	"naokiagents/service/core/application/library/ticketeventappend/dependencyhint"
)

func TestBuildPayload(t *testing.T) {
	p := dependencyhint.BuildPayload("peer-1", "file_overlap", "overlap", 0.5)
	if p.BlockerTicketID != "peer-1" || p.Confidence != 0.5 {
		t.Fatalf("payload = %+v", p)
	}
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	got, err := dependencyhint.DecodePayload(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.RuleKind != "file_overlap" {
		t.Fatalf("got %+v", got)
	}
}
