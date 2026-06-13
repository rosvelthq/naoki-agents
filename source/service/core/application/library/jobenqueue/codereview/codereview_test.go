package codereview_test

import (
	"testing"

	codereviewenqueue "naokiagents/service/core/application/library/jobenqueue/codereview"
	codereviewpayload "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/library/payload"
)

func TestJobRequest_DecodeContract(t *testing.T) {
	raw, err := codereviewenqueue.JobRequest{
		InstallationID: "123",
		RepoFullName:   "org/repo",
		PRNumber:       7,
		TicketID:       "t-1",
		AttemptID:      "att-1",
	}.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	p, err := codereviewpayload.DecodePayload(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.InstallationID != "123" || p.RepoFullName != "org/repo" || p.PRNumber != 7 {
		t.Fatalf("payload = %+v", p)
	}
	if p.TicketID != "t-1" || p.AttemptID != "att-1" {
		t.Fatalf("ticket/attempt = %+v", p)
	}
}

func TestJobRequest_IdempotencyKey(t *testing.T) {
	r := codereviewenqueue.JobRequest{AttemptID: "att-1", PRNumber: 7}
	if got := r.IdempotencyKey(); got != "attempt:att-1:code_review:pr:7" {
		t.Fatalf("idem = %q", got)
	}
}

func TestJobRequest_PayloadBytes_requiresAttemptAndPR(t *testing.T) {
	_, err := codereviewenqueue.JobRequest{PRNumber: 1}.PayloadBytes()
	if err == nil {
		t.Fatal("expected error without AttemptID")
	}
	_, err = codereviewenqueue.JobRequest{AttemptID: "att-1"}.PayloadBytes()
	if err == nil {
		t.Fatal("expected error without PRNumber")
	}
}
