package jobenqueue_test

import (
	"encoding/json"
	"testing"

	"naokiagents/service/core/application/library/jobenqueue"
)

func TestExecution_PayloadBytes(t *testing.T) {
	ref := "eval-uuid"
	raw, err := jobenqueue.Execution{TicketID: "t-1", EvaluationRef: &ref}.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["ticket_id"] != "t-1" {
		t.Fatalf("ticket_id = %v", doc["ticket_id"])
	}
	if doc["evaluation_ref"] != ref {
		t.Fatalf("evaluation_ref = %v", doc["evaluation_ref"])
	}
}

func TestExecution_PayloadBytes_NoRef(t *testing.T) {
	raw, err := jobenqueue.Execution{TicketID: "t-2"}.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if _, ok := doc["evaluation_ref"]; ok {
		t.Fatal("expected evaluation_ref omitted")
	}
}
