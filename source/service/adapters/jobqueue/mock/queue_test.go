package mock

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

func makeJob(key string) job.Job {
	return job.Job{
		Kind:           job.KindEvaluation,
		Payload:        []byte(`{"tickets":["t-1"]}`),
		IdempotencyKey: key,
		MaxAttempts:    3,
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
	if _, err := q.Claim(context.Background(), "w", nil); !errors.Is(err, output.ErrNoJob) {
		t.Fatalf("expected ErrNoJob, got %v", err)
	}
}

func TestClaim_OrdersByCreatedAt(t *testing.T) {
	q := New()
	q.Now = func() time.Time { return time.Unix(1000, 0).UTC() }
	first, _ := q.Enqueue(context.Background(), makeJob("k1"))
	q.Now = func() time.Time { return time.Unix(2000, 0).UTC() }
	_, _ = q.Enqueue(context.Background(), makeJob("k2"))

	claimed, err := q.Claim(context.Background(), "w", nil)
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

func TestFail_ReenqueuesUntilBudgetExhausted(t *testing.T) {
	q := New()
	ctx := context.Background()
	enq, _ := q.Enqueue(ctx, makeJob("k"))

	for i := 1; i <= 3; i++ {
		if _, err := q.Claim(ctx, "w", nil); err != nil {
			t.Fatalf("claim %d: %v", i, err)
		}
		if err := q.Fail(ctx, enq.ID, "boom"); err != nil {
			t.Fatalf("fail %d: %v", i, err)
		}
	}
	snap := q.Snapshot()
	if len(snap) != 1 || snap[0].Status != job.StatusFailed {
		t.Fatalf("expected terminal FAILED after exhausted budget, got %+v", snap)
	}
}

func TestComplete_TerminatesAndIsIdempotent(t *testing.T) {
	q := New()
	ctx := context.Background()
	enq, _ := q.Enqueue(ctx, makeJob("k"))
	_, _ = q.Claim(ctx, "w", nil)
	if err := q.Complete(ctx, enq.ID, job.StatusSucceeded, ""); err != nil {
		t.Fatal(err)
	}
	if err := q.Complete(ctx, enq.ID, job.StatusSucceeded, ""); err != nil {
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
	if snap[0].Status != job.StatusCancelled {
		t.Fatalf("expected CANCELLED, got %q", snap[0].Status)
	}
	if err := q.Cancel(ctx, enq.ID); err != nil {
		t.Fatalf("cancelling terminal job should be no-op, got %v", err)
	}
}
