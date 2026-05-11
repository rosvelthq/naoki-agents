package mock

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

func makeJob(idempotency string) job.Job {
	return job.Job{
		Kind:        job.KindEvaluation,
		Payload:     []byte(`{"tickets":["t-1"]}`),
		Idempotency: idempotency,
		MaxAttempts: 3,
	}
}

func TestEnqueue_Idempotent(t *testing.T) {
	q := New()
	ctx := context.Background()
	first, err := q.Enqueue(ctx, makeJob("ticket:t-1:evaluation"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := q.Enqueue(ctx, makeJob("ticket:t-1:evaluation"))
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID {
		t.Fatalf("enqueue should be idempotent, got %q vs %q", first.ID, second.ID)
	}
	if n := len(q.Snapshot()); n != 1 {
		t.Fatalf("expected 1 stored job, got %d", n)
	}
}

func TestClaim_EmptyReturnsErrNoJob(t *testing.T) {
	q := New()
	if _, _, err := q.Claim(context.Background(), "w", nil); !errors.Is(err, output.ErrNoJob) {
		t.Fatalf("expected ErrNoJob, got %v", err)
	}
}

func TestClaim_OrdersByCreatedAt(t *testing.T) {
	q := New()
	q.Now = func() time.Time { return time.Unix(1000, 0).UTC() }
	first, _ := q.Enqueue(context.Background(), makeJob("k1"))
	q.Now = func() time.Time { return time.Unix(2000, 0).UTC() }
	_, _ = q.Enqueue(context.Background(), makeJob("k2"))

	claimed, _, err := q.Claim(context.Background(), "w", nil)
	if err != nil {
		t.Fatal(err)
	}
	if claimed.ID != first.ID {
		t.Fatalf("claim should return oldest queued job, got %q", claimed.ID)
	}
	if claimed.Status != job.StatusRunning {
		t.Fatalf("claimed job should be RUNNING, got %q", claimed.Status)
	}
}

func TestFail_ExhaustsRetryBudget(t *testing.T) {
	q := New()
	q.Now = func() time.Time { return time.Unix(1000, 0).UTC() }
	ctx := context.Background()
	enq, _ := q.Enqueue(ctx, makeJob("k"))

	// First attempt: claim → fail (not exhausted)
	if _, _, err := q.Claim(ctx, "w", nil); err != nil {
		t.Fatal(err)
	}
	if err := q.Fail(ctx, enq.ID, "boom", time.Unix(2000, 0)); err != nil {
		t.Fatal(err)
	}
	// Job should be back to QUEUED with attempt 2.
	snap := q.Snapshot()
	for _, j := range snap {
		if j.ID == enq.ID {
			if j.Status != job.StatusQueued {
				t.Fatalf("expected QUEUED after fail, got %q", j.Status)
			}
			if j.Attempt != 2 {
				t.Fatalf("expected attempt 2, got %d", j.Attempt)
			}
		}
	}

	// Advance time past claimable_at so Claim picks it up.
	q.Now = func() time.Time { return time.Unix(2001, 0).UTC() }

	// Second attempt: claim → fail (should exhaust since max=3, attempt=2 → after fail attempt=3)
	if _, _, err := q.Claim(ctx, "w", nil); err != nil {
		t.Fatal(err)
	}
	if err := q.Fail(ctx, enq.ID, "boom again", time.Unix(3000, 0)); err != nil {
		t.Fatal(err)
	}
	// Now attempt=3 which equals max=3 → exhausted → FINISHED.
	snap = q.Snapshot()
	for _, j := range snap {
		if j.ID == enq.ID {
			if j.Status != job.StatusFinished {
				t.Fatalf("expected FINISHED after exhaustion, got %q (attempt=%d max=%d)", j.Status, j.Attempt, j.MaxAttempts)
			}
		}
	}
}

func TestComplete_TerminatesAndIsIdempotent(t *testing.T) {
	q := New()
	ctx := context.Background()
	enq, _ := q.Enqueue(ctx, makeJob("k"))
	_, _, _ = q.Claim(ctx, "w", nil)
	if err := q.Complete(ctx, enq.ID, job.LogStatusSucceeded, "", nil); err != nil {
		t.Fatal(err)
	}
	if err := q.Complete(ctx, enq.ID, job.LogStatusSucceeded, "", nil); err != nil {
		t.Fatalf("second complete should be no-op, got %v", err)
	}
}

func TestCancel_NonTerminalOnly(t *testing.T) {
	q := New()
	ctx := context.Background()
	enq, _ := q.Enqueue(ctx, makeJob("k"))
	if err := q.Cancel(ctx, enq.ID); err != nil {
		t.Fatal(err)
	}
	snap := q.Snapshot()
	if snap[0].Status != job.StatusFinished {
		t.Fatalf("expected FINISHED, got %q", snap[0].Status)
	}
	if err := q.Cancel(ctx, enq.ID); err != nil {
		t.Fatalf("cancelling terminal job should be no-op, got %v", err)
	}
}
