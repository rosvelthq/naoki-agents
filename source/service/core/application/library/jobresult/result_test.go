package jobresult_test

import (
	"encoding/json"
	"testing"

	"naokiagents/service/core/application/library/jobresult"
)

func TestWithEventID(t *testing.T) {
	raw := jobresult.WithEventID("evt-1")
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m["event_id"] != "evt-1" {
		t.Fatalf("got %v", m)
	}
	if jobresult.WithEventID("") != nil {
		t.Fatal("empty id should be nil")
	}
}

func TestWithEventIDs(t *testing.T) {
	raw := jobresult.WithEventIDs([]string{"a", "b"})
	var m map[string][]string
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if len(m["event_ids"]) != 2 {
		t.Fatalf("got %v", m)
	}
}
