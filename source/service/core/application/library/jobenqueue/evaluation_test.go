package jobenqueue_test

import (
	"encoding/json"
	"testing"

	"naokiagents/service/core/application/library/jobenqueue"
)

func TestEvaluation_PayloadBytes(t *testing.T) {
	ref := "eval-uuid"
	raw, err := jobenqueue.Evaluation{Tickets: []string{"t-1"}, SummaryRef: &ref}.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	tickets, ok := doc["tickets"].([]any)
	if !ok || len(tickets) != 1 || tickets[0] != "t-1" {
		t.Fatalf("tickets = %v", doc["tickets"])
	}
	if doc["summary_ref"] != ref {
		t.Fatalf("summary_ref = %v", doc["summary_ref"])
	}
}

func TestEvaluation_PayloadBytes_NoRef(t *testing.T) {
	raw, err := jobenqueue.Evaluation{Tickets: []string{"t-2"}}.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if _, ok := doc["summary_ref"]; ok {
		t.Fatal("expected summary_ref omitted")
	}
}
