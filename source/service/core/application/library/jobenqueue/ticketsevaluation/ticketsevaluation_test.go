package ticketsevaluation_test

import (
	"encoding/json"
	"testing"
	"time"

	evalenqueue "naokiagents/service/core/application/library/jobenqueue/ticketsevaluation"
	evalpayload "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/library/payload"
)

func TestJobRequest_PayloadBytes(t *testing.T) {
	ref := "eval-uuid"
	raw, err := evalenqueue.JobRequest{Tickets: []string{"t-1"}, SummaryRef: &ref}.PayloadBytes()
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
	if _, ok := doc["project_id"]; ok {
		t.Fatal("project_id must not be serialized")
	}
}

func TestJobRequest_PayloadBytes_NoRef(t *testing.T) {
	raw, err := evalenqueue.JobRequest{Tickets: []string{"t-2"}}.PayloadBytes()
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

func TestJobRequest_PayloadBytes_Errors(t *testing.T) {
	if _, err := (evalenqueue.JobRequest{}).PayloadBytes(); err == nil {
		t.Fatal("expected error for empty tickets")
	}
}

func TestJobRequest_IdempotencyAndLock(t *testing.T) {
	r := evalenqueue.JobRequest{Tickets: []string{"child-1"}, ProjectID: "p-1"}
	if got := r.IdempotencyKey(); got != "ticket:child-1:tickets_evaluation" {
		t.Fatalf("idem = %q", got)
	}
	if got := r.LockKey(); got != "project:p-1" {
		t.Fatalf("lock = %q", got)
	}
	if got := r.ClaimableDelay(); got != 30*time.Second {
		t.Fatalf("delay = %v", got)
	}
}

func TestJobRequest_DecodeContract(t *testing.T) {
	ref := "eval-1"
	raw, err := evalenqueue.JobRequest{Tickets: []string{"t-1"}, SummaryRef: &ref}.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	p, err := evalpayload.DecodePayload(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Tickets) != 1 || p.Tickets[0] != "t-1" {
		t.Fatalf("tickets = %v", p.Tickets)
	}
	if p.SummaryRef == nil || *p.SummaryRef != ref {
		t.Fatalf("summary_ref = %v", p.SummaryRef)
	}
}
