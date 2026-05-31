package jobenqueue_test

import (
	"encoding/json"
	"testing"

	"naokiagents/service/core/application/library/jobenqueue"
)

func TestDecomposition_PayloadBytes(t *testing.T) {
	raw, err := jobenqueue.Decomposition{TicketID: "t-1", EvaluationRef: "eval-1"}.PayloadBytes()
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
	if doc["evaluation_ref"] != "eval-1" {
		t.Fatalf("evaluation_ref = %v", doc["evaluation_ref"])
	}
}
