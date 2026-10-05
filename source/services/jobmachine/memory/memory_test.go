package memory_test

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"naokiagents/services/jobmachine"
	"naokiagents/services/jobmachine/conformance"
	"naokiagents/services/jobmachine/memory"
)

func TestConformance(t *testing.T) {
	var orgs atomic.Int64
	conformance.Run(t,
		func(t *testing.T) jobmachine.Queue { return memory.New() },
		func(t *testing.T) string { return fmt.Sprintf("org-%d", orgs.Add(1)) },
	)
}

// ReclaimStaleRunning fails RUNNING jobs whose last activity is older than
// the threshold, under the lease each was read with, and leaves the rest.
func TestReclaimStaleRunning(t *testing.T) {
	q := memory.New()
	ctx := context.Background()
	now := time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC)
	q.Now = func() time.Time { return now }
	enqueue := func(idem string) jobmachine.Job {
		t.Helper()
		j, err := q.Enqueue(ctx, jobmachine.Job{Kind: "K", Idempotency: idem})
		if err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Second) // distinct created_at: claim order is the enqueue order
		return j
	}
	stale := enqueue("stale")
	fresh := enqueue("fresh")
	queued := enqueue("queued")
	if got, _, err := q.Claim(ctx, "w-1", nil); err != nil || got.ID != stale.ID {
		t.Fatalf("claim = %v, %v; want %s", got.ID, err, stale.ID)
	}
	now = now.Add(10 * time.Minute)
	if got, _, err := q.Claim(ctx, "w-2", nil); err != nil || got.ID != fresh.ID {
		t.Fatalf("claim = %v, %v; want %s", got.ID, err, fresh.ID)
	}

	reclaimed, err := q.ReclaimStaleRunning(ctx, now.Add(-2*time.Minute), "stale")
	if err != nil {
		t.Fatal(err)
	}
	if len(reclaimed) != 1 || reclaimed[0].ID != stale.ID {
		t.Fatalf("reclaimed = %+v, want only %s", reclaimed, stale.ID)
	}
	snap := map[string]jobmachine.Job{}
	for _, j := range q.Snapshot() {
		snap[j.ID] = j
	}
	if j := snap[stale.ID]; j.Status != jobmachine.StatusQueued || j.Attempt != 2 {
		t.Fatalf("stale job = %+v, want QUEUED at attempt 2", j)
	}
	if j := snap[fresh.ID]; j.Status != jobmachine.StatusRunning || j.Attempt != 1 {
		t.Fatalf("fresh job = %+v, want it left RUNNING", j)
	}
	if j := snap[queued.ID]; j.Status != jobmachine.StatusQueued {
		t.Fatalf("queued job = %+v", j)
	}
	if again, err := q.ReclaimStaleRunning(ctx, now.Add(-2*time.Minute), "stale"); err != nil || len(again) != 0 {
		t.Fatalf("second reclaim = %+v, %v; want nothing", again, err)
	}
	// The reclaimed worker's lease is gone.
	if err := q.Complete(ctx, jobmachine.Lease{JobID: stale.ID, ID: reclaimed[0].LeaseID}, jobmachine.LogStatusSucceeded, "", nil); !errors.Is(err, jobmachine.ErrLeaseLost) {
		t.Fatalf("complete by the reclaimed worker: err = %v, want ErrLeaseLost", err)
	}
}
