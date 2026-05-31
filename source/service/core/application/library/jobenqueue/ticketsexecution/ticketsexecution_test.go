package ticketsexecution_test

import (
	"encoding/json"
	"testing"

	execenqueue "naokiagents/service/core/application/library/jobenqueue/ticketsexecution"
	"naokiagents/service/core/domain/job"
)

func TestJobRequest_PayloadBytes(t *testing.T) {
	ref := "eval-uuid"
	raw, err := execenqueue.JobRequest{TicketID: "t-1", EvaluationRef: &ref}.PayloadBytes()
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

func TestJobRequest_PayloadBytes_NoRef(t *testing.T) {
	raw, err := execenqueue.JobRequest{TicketID: "t-2"}.PayloadBytes()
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

func TestJobRequest_IdempotencyKey(t *testing.T) {
	ref := "eval-1"
	r := execenqueue.JobRequest{TicketID: "t-1", EvaluationRef: &ref}
	if r.Kind() != job.KindExecution {
		t.Fatalf("kind = %s", r.Kind())
	}
	if got := r.IdempotencyKey(); got != "ticket:t-1:tickets_execution" {
		t.Fatalf("idem = %q", got)
	}
}
