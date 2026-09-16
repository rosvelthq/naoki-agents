package ticketactionrun_test

import (
	"testing"

	"naokiagents/service/core/application/library/jobenqueue/ticketactionrun"
	"naokiagents/service/core/domain/job"
)

func TestJobRequest_DecodeContract(t *testing.T) {
	t.Parallel()
	req := ticketactionrun.JobRequest{
		TicketID:  "t-1",
		RunID:     "run-1",
		AttemptID: "att-1",
	}
	if req.Kind() != job.KindTicketActionRun {
		t.Fatalf("kind = %s", req.Kind())
	}
	raw, err := req.PayloadBytes()
	if err != nil {
		t.Fatal(err)
	}
	p, err := ticketactionrun.Unmarshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.TicketID != "t-1" || p.RunID != "run-1" || p.AttemptID != "att-1" {
		t.Fatalf("payload = %+v", p)
	}
}

func TestKindValid(t *testing.T) {
	if !job.KindTicketActionRun.IsValid() {
		t.Fatal("TICKET_ACTION_RUN must be valid")
	}
	if job.KindTicketActionRun.EnqueuePackageName() != "ticketactionrun" {
		t.Fatalf("enqueue package = %q", job.KindTicketActionRun.EnqueuePackageName())
	}
}
