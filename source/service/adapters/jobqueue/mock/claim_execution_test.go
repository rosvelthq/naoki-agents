package mock_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/adapters/jobqueue/mock"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

func ticketOrgMap(m map[string]string) func(string) (string, bool) {
	return func(ticketID string) (string, bool) {
		org, ok := m[ticketID]
		return org, ok
	}
}

func enqueueExecution(q *mock.Queue, ticketID string, createdAt time.Time) {
	_, _ = q.Enqueue(context.Background(), job.Job{
		Kind:        job.KindExecution,
		Idempotency: "ticket:" + ticketID + ":tickets_execution",
		Payload:     []byte(`{"ticket_id":"` + ticketID + `"}`),
		CreatedAt:   createdAt,
	})
}

func TestClaimExecution_UnderOrgCap(t *testing.T) {
	now := time.Date(2026, 6, 18, 12, 0, 0, 0, time.UTC)
	q := mock.New()
	q.Now = func() time.Time { return now }
	q.TicketOrg = ticketOrgMap(map[string]string{"t-a": "org-a"})

	enqueueExecution(q, "t-a", now)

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
	q := mock.New()
	q.Now = func() time.Time { return now }
	q.TicketOrg = ticketOrgMap(map[string]string{
		"t-a1": "org-a",
		"t-a2": "org-a",
		"t-b1": "org-b",
	})

	enqueueExecution(q, "t-a1", now)
	enqueueExecution(q, "t-a2", now.Add(time.Second))
	enqueueExecution(q, "t-b1", now.Add(2*time.Second))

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
	q := mock.New()
	q.Now = func() time.Time { return now }
	q.TicketOrg = ticketOrgMap(map[string]string{
		"t-a": "org-a",
		"t-b": "org-b",
	})

	enqueueExecution(q, "t-a", now)
	enqueueExecution(q, "t-b", now.Add(time.Second))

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
	q := mock.New()
	q.Now = func() time.Time { return now }
	q.TicketOrg = ticketOrgMap(map[string]string{
		"t-a1": "org-a",
		"t-a2": "org-a",
	})

	enqueueExecution(q, "t-a2", now.Add(time.Second))
	enqueueExecution(q, "t-a1", now)

	got, _, err := q.ClaimExecution(context.Background(), "w-1", 1, 2)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if got.Idempotency != "ticket:t-a1:tickets_execution" {
		t.Fatalf("claimed %q, want older t-a1 job", got.Idempotency)
	}
}

func TestClaimExecution_InvalidPayloadNotClaimable(t *testing.T) {
	now := time.Date(2026, 6, 18, 12, 0, 0, 0, time.UTC)
	q := mock.New()
	q.Now = func() time.Time { return now }
	q.TicketOrg = ticketOrgMap(map[string]string{"t-a": "org-a"})

	_, _ = q.Enqueue(context.Background(), job.Job{
		Kind:        job.KindExecution,
		Idempotency: "bad",
		Payload:     []byte(`{}`),
		CreatedAt:   now,
	})

	_, _, err := q.ClaimExecution(context.Background(), "w-1", 1, 2)
	if !errors.Is(err, output.ErrNoJob) {
		t.Fatalf("err = %v, want ErrNoJob", err)
	}
}
