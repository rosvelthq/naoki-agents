package memory_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/services/jobmachine"
	"naokiagents/services/jobmachine/memory"
)

const (
	kindEvaluation jobmachine.Kind = "TICKETS_EVALUATION"
	kindExecution  jobmachine.Kind = "TICKETS_EXECUTION"
)

func enqueueExecution(q *memory.Queue, orgID, ticketID string, createdAt time.Time) {
	_, _ = q.Enqueue(context.Background(), jobmachine.Job{
		OrganizationID: orgID,
		Kind:           kindExecution,
		Idempotency:    "ticket:" + ticketID + ":tickets_execution",
		Payload:        []byte(`{"ticket_id":"` + ticketID + `"}`),
		CreatedAt:      createdAt,
	})
}

func TestClaimCapped_UnderOrgCap(t *testing.T) {
	now := time.Date(2026, 6, 18, 12, 0, 0, 0, time.UTC)
	q := memory.New()
	q.Now = func() time.Time { return now }

	enqueueExecution(q, "org-a", "t-a", now)

	got, _, err := q.ClaimCapped(context.Background(), "w-1", kindExecution, jobmachine.Caps{Total: 2, PerOrganization: 1})
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if got.Idempotency != "ticket:t-a:tickets_execution" {
		t.Fatalf("claimed %q", got.Idempotency)
	}
}

func TestClaimCapped_OrgCapSkipsSameOrg(t *testing.T) {
	now := time.Date(2026, 6, 18, 12, 0, 0, 0, time.UTC)
	q := memory.New()
	q.Now = func() time.Time { return now }

	enqueueExecution(q, "org-a", "t-a1", now)
	enqueueExecution(q, "org-a", "t-a2", now.Add(time.Second))
	enqueueExecution(q, "org-b", "t-b1", now.Add(2*time.Second))

	if _, _, err := q.ClaimCapped(context.Background(), "w-1", kindExecution, jobmachine.Caps{Total: 3, PerOrganization: 1}); err != nil {
		t.Fatalf("first claim: %v", err)
	}
	got, _, err := q.ClaimCapped(context.Background(), "w-2", kindExecution, jobmachine.Caps{Total: 3, PerOrganization: 1})
	if err != nil {
		t.Fatalf("second claim: %v", err)
	}
	if got.Idempotency != "ticket:t-b1:tickets_execution" {
		t.Fatalf("second claim = %q, want org-b job (org-a at cap)", got.Idempotency)
	}
}

func TestClaimCapped_GlobalCap(t *testing.T) {
	now := time.Date(2026, 6, 18, 12, 0, 0, 0, time.UTC)
	q := memory.New()
	q.Now = func() time.Time { return now }

	enqueueExecution(q, "org-a", "t-a", now)
	enqueueExecution(q, "org-b", "t-b", now.Add(time.Second))

	if _, _, err := q.ClaimCapped(context.Background(), "w-1", kindExecution, jobmachine.Caps{Total: 2, PerOrganization: 2}); err != nil {
		t.Fatalf("first claim: %v", err)
	}
	if _, _, err := q.ClaimCapped(context.Background(), "w-2", kindExecution, jobmachine.Caps{Total: 2, PerOrganization: 2}); err != nil {
		t.Fatalf("second claim: %v", err)
	}
	_, _, err := q.ClaimCapped(context.Background(), "w-3", kindExecution, jobmachine.Caps{Total: 2, PerOrganization: 2})
	if !errors.Is(err, jobmachine.ErrNoJob) {
		t.Fatalf("third claim err = %v, want ErrNoJob", err)
	}
}

func TestClaimCapped_FCFSWithinOrg(t *testing.T) {
	now := time.Date(2026, 6, 18, 12, 0, 0, 0, time.UTC)
	q := memory.New()
	q.Now = func() time.Time { return now }

	enqueueExecution(q, "org-a", "t-a2", now.Add(time.Second))
	enqueueExecution(q, "org-a", "t-a1", now)

	got, _, err := q.ClaimCapped(context.Background(), "w-1", kindExecution, jobmachine.Caps{Total: 2, PerOrganization: 1})
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if got.Idempotency != "ticket:t-a1:tickets_execution" {
		t.Fatalf("claimed %q, want older t-a1 job", got.Idempotency)
	}
}

// Rows without organization count against each other, not against an org.
func TestClaimCapped_RowsWithoutOrganizationShareOneBucket(t *testing.T) {
	now := time.Date(2026, 6, 18, 12, 0, 0, 0, time.UTC)
	q := memory.New()
	q.Now = func() time.Time { return now }

	enqueueExecution(q, "", "t-1", now)
	enqueueExecution(q, "", "t-2", now.Add(time.Second))
	enqueueExecution(q, "org-a", "t-a", now.Add(2*time.Second))

	caps := jobmachine.Caps{Total: 3, PerOrganization: 1}
	if _, _, err := q.ClaimCapped(context.Background(), "w-1", kindExecution, caps); err != nil {
		t.Fatalf("first claim: %v", err)
	}
	got, _, err := q.ClaimCapped(context.Background(), "w-2", kindExecution, caps)
	if err != nil {
		t.Fatalf("second claim: %v", err)
	}
	if got.Idempotency != "ticket:t-a:tickets_execution" {
		t.Fatalf("second claim = %q, want org-a job (no-org bucket at cap)", got.Idempotency)
	}
}

// Only the requested kind is claimed and counted.
func TestClaimCapped_OnlyItsKind(t *testing.T) {
	now := time.Date(2026, 6, 18, 12, 0, 0, 0, time.UTC)
	q := memory.New()
	q.Now = func() time.Time { return now }
	_, _ = q.Enqueue(context.Background(), jobmachine.Job{OrganizationID: "org-a", Kind: kindEvaluation, Idempotency: "eval", CreatedAt: now})

	_, _, err := q.ClaimCapped(context.Background(), "w-1", kindExecution, jobmachine.Caps{Total: 1, PerOrganization: 1})
	if !errors.Is(err, jobmachine.ErrNoJob) {
		t.Fatalf("err = %v, want ErrNoJob for another kind", err)
	}
}
