package memory_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/adapters/jobqueue/memory"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

func enqueueExecution(q *memory.Queue, orgID, ticketID string, createdAt time.Time) {
	_, _ = q.Enqueue(context.Background(), job.Job{
		OrganizationID: orgID,
		Kind:           job.KindExecution,
		Idempotency:    "ticket:" + ticketID + ":tickets_execution",
		Payload:        []byte(`{"ticket_id":"` + ticketID + `"}`),
		CreatedAt:      createdAt,
	})
}

func TestClaimExecution_UnderOrgCap(t *testing.T) {
	now := time.Date(2026, 6, 18, 12, 0, 0, 0, time.UTC)
	q := memory.New()
	q.Now = func() time.Time { return now }

	enqueueExecution(q, "org-a", "t-a", now)

	got, _, err := q.ClaimExecution(context.Background(), "w-1", 1, 2)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if got.Idempotency != "ticket:t-a:tickets_execution" {
		t.Fatalf("claimed %q", got.Idempotency)
	}
}

func TestClaimExecution_OrgCapSkipsSameOrg(t *testing.T) {
	now := time.Date(2026, 6, 18, 12, 0, 0, 0, time.UTC)
	q := memory.New()
	q.Now = func() time.Time { return now }

	enqueueExecution(q, "org-a", "t-a1", now)
	enqueueExecution(q, "org-a", "t-a2", now.Add(time.Second))
	enqueueExecution(q, "org-b", "t-b1", now.Add(2*time.Second))

	if _, _, err := q.ClaimExecution(context.Background(), "w-1", 1, 3); err != nil {
		t.Fatalf("first claim: %v", err)
	}
	got, _, err := q.ClaimExecution(context.Background(), "w-2", 1, 3)
	if err != nil {
		t.Fatalf("second claim: %v", err)
	}
	if got.Idempotency != "ticket:t-b1:tickets_execution" {
		t.Fatalf("second claim = %q, want org-b job (org-a at cap)", got.Idempotency)
	}
}

func TestClaimExecution_GlobalCap(t *testing.T) {
	now := time.Date(2026, 6, 18, 12, 0, 0, 0, time.UTC)
	q := memory.New()
	q.Now = func() time.Time { return now }

	enqueueExecution(q, "org-a", "t-a", now)
	enqueueExecution(q, "org-b", "t-b", now.Add(time.Second))

	if _, _, err := q.ClaimExecution(context.Background(), "w-1", 2, 2); err != nil {
		t.Fatalf("first claim: %v", err)
	}
	if _, _, err := q.ClaimExecution(context.Background(), "w-2", 2, 2); err != nil {
		t.Fatalf("second claim: %v", err)
	}
	_, _, err := q.ClaimExecution(context.Background(), "w-3", 2, 2)
	if !errors.Is(err, output.ErrNoJob) {
		t.Fatalf("third claim err = %v, want ErrNoJob", err)
	}
}

func TestClaimExecution_FCFSWithinOrg(t *testing.T) {
	now := time.Date(2026, 6, 18, 12, 0, 0, 0, time.UTC)
	q := memory.New()
	q.Now = func() time.Time { return now }

	enqueueExecution(q, "org-a", "t-a2", now.Add(time.Second))
	enqueueExecution(q, "org-a", "t-a1", now)

	got, _, err := q.ClaimExecution(context.Background(), "w-1", 1, 2)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if got.Idempotency != "ticket:t-a1:tickets_execution" {
		t.Fatalf("claimed %q, want older t-a1 job", got.Idempotency)
	}
}

func TestClaimExecution_UsesTicketOrgWhenOrgIDEmpty(t *testing.T) {
	now := time.Date(2026, 6, 18, 12, 0, 0, 0, time.UTC)
	q := memory.New()
	q.Now = func() time.Time { return now }
	q.TicketOrg = func(ticketID string) (string, bool) {
		if ticketID == "t-a" {
			return "org-a", true
		}
		return "", false
	}

	_, _ = q.Enqueue(context.Background(), job.Job{
		Kind:        job.KindExecution,
		Idempotency: "ticket:t-a:tickets_execution",
		Payload:     []byte(`{"ticket_id":"t-a"}`),
		CreatedAt:   now,
	})

	got, _, err := q.ClaimExecution(context.Background(), "w-1", 1, 2)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if got.Idempotency != "ticket:t-a:tickets_execution" {
		t.Fatalf("claimed %q", got.Idempotency)
	}
}

func TestClaimExecution_MissingOrgNotClaimable(t *testing.T) {
	now := time.Date(2026, 6, 18, 12, 0, 0, 0, time.UTC)
	q := memory.New()
	q.Now = func() time.Time { return now }

	_, _ = q.Enqueue(context.Background(), job.Job{
		Kind:        job.KindExecution,
		Idempotency: "bad",
		Payload:     []byte(`{"ticket_id":"t-a"}`),
		CreatedAt:   now,
	})

	_, _, err := q.ClaimExecution(context.Background(), "w-1", 1, 2)
	if !errors.Is(err, output.ErrNoJob) {
		t.Fatalf("err = %v, want ErrNoJob", err)
	}
}
