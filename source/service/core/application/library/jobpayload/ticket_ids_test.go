package jobpayload_test

import (
	"testing"

	"naokiagents/service/core/application/library/jobenqueue"
	codereviewenqueue "naokiagents/service/core/application/library/jobenqueue/codereview"
	sendemailenqueue "naokiagents/service/core/application/library/jobenqueue/sendemail"
	evalenqueue "naokiagents/service/core/application/library/jobenqueue/ticketsevaluation"
	execenqueue "naokiagents/service/core/application/library/jobenqueue/ticketsexecution"
	"naokiagents/service/core/application/library/jobpayload"
)

func TestTicketIDsFromRaw_evaluation(t *testing.T) {
	raw, err := evalenqueue.JobRequest{Tickets: []string{"t-1", "t-2"}}.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	ids, err := jobpayload.TicketIDsFromRaw(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 || ids[0] != "t-1" || ids[1] != "t-2" {
		t.Fatalf("ids = %v", ids)
	}
}

func TestTicketIDsFromRaw_execution(t *testing.T) {
	raw, err := execenqueue.JobRequest{TicketID: "t-1"}.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	ids, err := jobpayload.TicketIDsFromRaw(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != "t-1" {
		t.Fatalf("ids = %v", ids)
	}
}

func TestTicketIDsFromRaw_codeReview(t *testing.T) {
	raw, err := codereviewenqueue.JobRequest{
		InstallationID: "1",
		RepoFullName:   "o/r",
		PRNumber:       42,
		TicketID:       "t-1",
		AttemptID:      "att-1",
	}.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	ids, err := jobpayload.TicketIDsFromRaw(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != "t-1" {
		t.Fatalf("ids = %v", ids)
	}
}

func TestTicketIDsFromRaw_nonTicketJob(t *testing.T) {
	raw, err := sendemailenqueue.JobRequest{
		To: "a@b.c", From: "noreply@x.y", Subject: "hi",
		JobConfiguration: jobenqueue.JobConfiguration{CustomIdempotencyKey: "idem"},
	}.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	ids, err := jobpayload.TicketIDsFromRaw(raw)
	if err != nil {
		t.Fatal(err)
	}
	if ids != nil {
		t.Fatalf("expected nil ids, got %v", ids)
	}
}
