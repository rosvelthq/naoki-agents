package memory

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"naokiagents/services/jobmachine"
)

const (
	kindEvaluation jobmachine.Kind = "TICKETS_EVALUATION"
	kindExecution  jobmachine.Kind = "TICKETS_EXECUTION"
)

func makeJob(idempotency string) jobmachine.Job {
	return jobmachine.Job{
		Kind:        kindEvaluation,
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
	if _, _, err := q.Claim(context.Background(), "w", nil); !errors.Is(err, jobmachine.ErrNoJob) {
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
	if claimed.Status != jobmachine.StatusRunning {
		t.Fatalf("claimed job should be RUNNING, got %q", claimed.Status)
	}
}

func TestFail_ExhaustsRetryBudget(t *testing.T) {
	q := New()
	q.Now = func() time.Time { return time.Unix(1000, 0).UTC() }
	ctx := context.Background()
	enq, _ := q.Enqueue(ctx, makeJob("k"))

	// First attempt: claim → fail (not exhausted)
	_, first, err := q.Claim(ctx, "w", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.Fail(ctx, first.Lease(), "boom", time.Unix(2000, 0)); err != nil {
		t.Fatal(err)
	}
	// Job should be back to QUEUED with attempt 2.
	snap := q.Snapshot()
	for _, j := range snap {
		if j.ID == enq.ID {
			if j.Status != jobmachine.StatusQueued {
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
	_, second, err := q.Claim(ctx, "w", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.Fail(ctx, second.Lease(), "boom again", time.Unix(3000, 0)); err != nil {
		t.Fatal(err)
	}
	// Now attempt=3 which equals max=3 → exhausted → FINISHED.
	snap = q.Snapshot()
	for _, j := range snap {
		if j.ID == enq.ID {
			if j.Status != jobmachine.StatusFinished {
				t.Fatalf("expected FINISHED after exhaustion, got %q (attempt=%d max=%d)", j.Status, j.Attempt, j.MaxAttempts)
			}
		}
	}
}

func TestComplete_TerminatesOnceThenTheLeaseIsGone(t *testing.T) {
	q := New()
	ctx := context.Background()
	_, _ = q.Enqueue(ctx, makeJob("k"))
	_, claim, _ := q.Claim(ctx, "w", nil)
	if err := q.Complete(ctx, claim.Lease(), jobmachine.LogStatusSucceeded, "", nil); err != nil {
		t.Fatal(err)
	}
	if err := q.Complete(ctx, claim.Lease(), jobmachine.LogStatusSucceeded, "", nil); !errors.Is(err, jobmachine.ErrLeaseLost) {
		t.Fatalf("second complete err = %v, want ErrLeaseLost", err)
	}
}

// A worker that lost its claim cannot close the next attempt or its log.
func TestStaleLeaseCannotCloseTheNextAttempt(t *testing.T) {
	q := New()
	q.Now = func() time.Time { return time.Unix(1000, 0).UTC() }
	ctx := context.Background()
	_, _ = q.Enqueue(ctx, makeJob("k"))
	_, zombie, _ := q.Claim(ctx, "w-old", nil)
	if err := q.Fail(ctx, zombie.Lease(), "reclaimed", time.Unix(1000, 0)); err != nil {
		t.Fatal(err)
	}
	_, current, err := q.Claim(ctx, "w-new", nil)
	if err != nil {
		t.Fatal(err)
	}

	for name, write := range map[string]func() error{
		"complete": func() error { return q.Complete(ctx, zombie.Lease(), jobmachine.LogStatusSucceeded, "late", nil) },
		"fail":     func() error { return q.Fail(ctx, zombie.Lease(), "late", time.Unix(1000, 0)) },
		"snooze":   func() error { return q.Snooze(ctx, zombie.Lease(), "late", time.Unix(1000, 0)) },
	} {
		if err := write(); !errors.Is(err, jobmachine.ErrLeaseLost) {
			t.Fatalf("%s with a stale lease: err = %v, want ErrLeaseLost", name, err)
		}
	}
	for _, j := range q.Snapshot() {
		if j.Status != jobmachine.StatusRunning || j.LeaseID != current.ID {
			t.Fatalf("job = %+v, want still RUNNING under %s", j, current.ID)
		}
	}
	if err := q.Complete(ctx, current.Lease(), jobmachine.LogStatusSucceeded, "", nil); err != nil {
		t.Fatalf("current lease complete: %v", err)
	}
}

// Enqueue keeps the caller's delay.
func TestEnqueue_KeepsClaimableAt(t *testing.T) {
	q := New()
	q.Now = func() time.Time { return time.Unix(1000, 0).UTC() }
	ctx := context.Background()
	j := makeJob("k")
	j.ClaimableAt = time.Unix(5000, 0).UTC()
	_, _ = q.Enqueue(ctx, j)
	if _, _, err := q.Claim(ctx, "w", nil); !errors.Is(err, jobmachine.ErrNoJob) {
		t.Fatalf("claim before claimable_at: err = %v, want ErrNoJob", err)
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
	if snap[0].Status != jobmachine.StatusFinished {
		t.Fatalf("expected FINISHED, got %q", snap[0].Status)
	}
	if err := q.Cancel(ctx, enq.ID); err != nil {
		t.Fatalf("cancelling terminal job should be no-op, got %v", err)
	}
}

func enqueueKeyed(t *testing.T, q *Queue, idem string, createdAt time.Time, keys ...string) jobmachine.Job {
	t.Helper()
	got, err := q.Enqueue(context.Background(), jobmachine.Job{
		Kind:        kindExecution,
		Idempotency: idem,
		CreatedAt:   createdAt,
		Keys:        keys,
		// The queue must not look here: only keys decide.
		Payload: []byte(`{"ticket_id":"t-payload-only"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func ids(jobs []jobmachine.Job) []string {
	var out []string
	for _, j := range jobs {
		out = append(out, j.ID)
	}
	return out
}

func TestListByKeys_MatchesAnyKeyNewestFirst(t *testing.T) {
	q := New()
	ctx := context.Background()
	base := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)
	oldest := enqueueKeyed(t, q, "a", base, "ticket:t-1")
	middle := enqueueKeyed(t, q, "b", base.Add(time.Minute), "project:p-1", "repo:r-1")
	newest := enqueueKeyed(t, q, "c", base.Add(2*time.Minute), "repo:r-1")
	enqueueKeyed(t, q, "d", base.Add(3*time.Minute), "ticket:t-2")
	enqueueKeyed(t, q, "e", base.Add(4*time.Minute))

	got, err := q.ListByKeys(ctx, []string{"ticket:t-1", "repo:r-1"}, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{newest.ID, middle.ID, oldest.ID}
	if g := ids(got); !slices.Equal(g, want) {
		t.Fatalf("got %v, want %v (any key, newest first)", g, want)
	}

	// The payload is not consulted.
	none, err := q.ListByKeys(ctx, []string{"ticket:t-payload-only"}, false)
	if err != nil || len(none) != 0 {
		t.Fatalf("got %v err %v, want nothing for a key found only in the payload", ids(none), err)
	}
}

func TestListByKeys_ActiveOnlyDropsClosedJobs(t *testing.T) {
	q := New()
	ctx := context.Background()
	base := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)
	running := enqueueKeyed(t, q, "a", base, "ticket:t-1")
	if got, _, err := q.Claim(ctx, "w", nil); err != nil || got.ID != running.ID {
		t.Fatalf("claim = %v, %v; want the oldest job", got.ID, err)
	}
	cancelled := enqueueKeyed(t, q, "b", base.Add(time.Minute), "ticket:t-1")
	if err := q.Cancel(ctx, cancelled.ID); err != nil {
		t.Fatal(err)
	}
	queued := enqueueKeyed(t, q, "c", base.Add(2*time.Minute), "ticket:t-1")

	all, err := q.ListByKeys(ctx, []string{"ticket:t-1"}, false)
	if err != nil || len(all) != 3 {
		t.Fatalf("all = %v err %v, want 3", ids(all), err)
	}
	active, err := q.ListByKeys(ctx, []string{"ticket:t-1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if g := ids(active); !slices.Equal(g, []string{queued.ID, running.ID}) {
		t.Fatalf("active = %v, want the queued and the running one, newest first", g)
	}
}

func TestListByKeys_NoKeysReturnsNothing(t *testing.T) {
	q := New()
	enqueueKeyed(t, q, "a", time.Now(), "ticket:t-1")
	for _, keys := range [][]string{nil, {}} {
		got, err := q.ListByKeys(context.Background(), keys, false)
		if err != nil || len(got) != 0 {
			t.Fatalf("keys %v: got %v err %v, want nothing", keys, ids(got), err)
		}
	}
}

func TestEnqueue_KeepsKeys(t *testing.T) {
	q := New()
	got := enqueueKeyed(t, q, "a", time.Now(), "ticket:t-1", "project:p-1")
	if !slices.Equal(got.Keys, []string{"ticket:t-1", "project:p-1"}) {
		t.Fatalf("keys = %v", got.Keys)
	}
}
