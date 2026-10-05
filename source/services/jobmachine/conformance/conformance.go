// Package conformance is the suite every [jobmachine.Queue] driver passes.
// It speaks only the interface: a driver's own storage details (SQL, indexes)
// are tested in the driver's package.
package conformance

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"naokiagents/services/jobmachine"
)

// Run runs the suite. newQueue returns a queue for one test; queues may share
// storage, so every scenario uses a Kind and keys of its own and never
// touches rows it did not enqueue. newOrg returns an organization id a job
// can carry (a database driver may need a real row; a memory one can invent).
func Run(t *testing.T, newQueue func(t *testing.T) jobmachine.Queue, newOrg func(t *testing.T) string) {
	t.Helper()
	scenarios := []struct {
		name string
		run  func(t *testing.T, h *harness)
	}{
		{"ClaimWritesTheLeaseAndItsLog", claimWritesTheLeaseAndItsLog},
		{"ClaimOrdersByPriorityThenAge", claimOrdersByPriorityThenAge},
		{"ClaimFiltersByKind", claimFiltersByKind},
		{"AStaleLeaseCannotCloseTheNextAttempt", aStaleLeaseCannotCloseTheNextAttempt},
		{"CancelWinsOverTheRunningWorker", cancelWinsOverTheRunningWorker},
		{"LockKeyIsMutualExclusionUnderConcurrency", lockKeyIsMutualExclusionUnderConcurrency},
		{"ClaimCappedHoldsTheCapsUnderConcurrency", claimCappedHoldsTheCapsUnderConcurrency},
		{"ClaimCappedRejectsNonPositiveCaps", claimCappedRejectsNonPositiveCaps},
		{"ListByKeysMatchesAnyKeyNewestFirst", listByKeysMatchesAnyKeyNewestFirst},
		{"ListByKeysActiveOnly", listByKeysActiveOnly},
		{"EnqueueRespectsClaimableAt", enqueueRespectsClaimableAt},
		{"EnqueueIsIdempotentWhileActive", enqueueIsIdempotentWhileActive},
		{"FailSpendsAttemptsAndExhausts", failSpendsAttemptsAndExhausts},
		{"SnoozeKeepsTheAttempt", snoozeKeepsTheAttempt},
		{"GetAndTouch", getAndTouch},
	}
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			sc.run(t, &harness{t: t, q: newQueue(t), newOrg: newOrg, kind: uniqueKind(t)})
		})
	}
}

var seq atomic.Int64

func randomHex(t *testing.T, n int) string {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}

// uniqueKind is a kind no other scenario or worker claims.
func uniqueKind(t *testing.T) jobmachine.Kind {
	t.Helper()
	return jobmachine.Kind("CONFORMANCE_" + randomHex(t, 8))
}

// harness is one scenario's queue and the identity it enqueues under.
type harness struct {
	t      *testing.T
	q      jobmachine.Queue
	newOrg func(t *testing.T) string
	kind   jobmachine.Kind
	uid    string
}

// unique is a token no other scenario shares, for keys and lock keys.
func (h *harness) unique() string {
	if h.uid == "" {
		h.uid = randomHex(h.t, 8)
	}
	return h.uid
}

func (h *harness) org() string {
	h.t.Helper()
	return h.newOrg(h.t)
}

// enqueue enqueues a job of the scenario's kind, claimable right away, under
// an idempotency key of its own. opts adjust the job before it is enqueued.
func (h *harness) enqueue(org string, opts ...func(*jobmachine.Job)) jobmachine.Job {
	h.t.Helper()
	j := jobmachine.Job{
		Kind:           h.kind,
		OrganizationID: org,
		Payload:        []byte(`{}`),
		ClaimableAt:    time.Now().Add(-time.Second),
		Idempotency:    fmt.Sprintf("%s:%d", h.kind, seq.Add(1)),
	}
	for _, opt := range opts {
		opt(&j)
	}
	got, err := h.q.Enqueue(context.Background(), j)
	if err != nil {
		h.t.Fatalf("enqueue: %v", err)
	}
	return got
}

func withLockKey(k string) func(*jobmachine.Job) { return func(j *jobmachine.Job) { j.LockKey = k } }
func withKeys(k ...string) func(*jobmachine.Job) { return func(j *jobmachine.Job) { j.Keys = k } }
func withPriority(p int) func(*jobmachine.Job)   { return func(j *jobmachine.Job) { j.Priority = p } }

func (h *harness) claim(worker string) (jobmachine.Job, jobmachine.JobLog, error) {
	return h.q.Claim(context.Background(), worker, []jobmachine.Kind{h.kind})
}

func (h *harness) mustClaim(worker string) (jobmachine.Job, jobmachine.JobLog) {
	h.t.Helper()
	j, l, err := h.claim(worker)
	if err != nil {
		h.t.Fatalf("claim %s: %v", worker, err)
	}
	return j, l
}

func (h *harness) get(id string) jobmachine.Job {
	h.t.Helper()
	j, err := h.q.GetByID(context.Background(), id)
	if err != nil {
		h.t.Fatalf("get %s: %v", id, err)
	}
	if j == nil {
		h.t.Fatalf("get %s: not found", id)
	}
	return *j
}

func ids(jobs []jobmachine.Job) []string {
	var out []string
	for _, j := range jobs {
		out = append(out, j.ID)
	}
	return out
}

// pause separates two enqueues enough for created_at to order them in every
// driver.
func pause() { time.Sleep(3 * time.Millisecond) }

// A claim's job row and its RUNNING log are written together, and the lease
// is the log.
func claimWritesTheLeaseAndItsLog(t *testing.T, h *harness) {
	org := h.org()
	enq := h.enqueue(org)

	got, log := h.mustClaim("w-1")
	if got.ID != enq.ID || got.Status != jobmachine.StatusRunning || got.LeaseID == "" || got.LeaseID != log.ID {
		t.Fatalf("job = %+v, log = %+v; want the row RUNNING under the log's id", got, log)
	}
	if log.JobID != enq.ID || log.Status != jobmachine.LogStatusRunning || log.LockedBy != "w-1" || log.OrganizationID != org {
		t.Fatalf("log = %+v", log)
	}
	if log.Lease() != (jobmachine.Lease{JobID: enq.ID, ID: log.ID}) {
		t.Fatalf("log.Lease() = %+v", log.Lease())
	}
	if got.LastActivityAt == nil {
		t.Fatal("a claimed job carries a last activity")
	}
	stored := h.get(enq.ID)
	if stored.Status != jobmachine.StatusRunning || stored.LeaseID != log.ID {
		t.Fatalf("stored = %+v", stored)
	}
	if _, _, err := h.claim("w-2"); !errors.Is(err, jobmachine.ErrNoJob) {
		t.Fatalf("second claim of the only row: err = %v, want ErrNoJob", err)
	}
}

func claimOrdersByPriorityThenAge(t *testing.T, h *harness) {
	org := h.org()
	oldLow := h.enqueue(org)
	pause()
	newLow := h.enqueue(org)
	pause()
	high := h.enqueue(org, withPriority(5))

	for i, want := range []string{high.ID, oldLow.ID, newLow.ID} {
		if got, _ := h.mustClaim(fmt.Sprintf("w-%d", i)); got.ID != want {
			t.Fatalf("claim %d = %s, want %s: higher priority first, then oldest", i, got.ID, want)
		}
	}
}

func claimFiltersByKind(t *testing.T, h *harness) {
	h.enqueue(h.org())
	other := uniqueKind(t)
	if _, _, err := h.q.Claim(context.Background(), "w", []jobmachine.Kind{other}); !errors.Is(err, jobmachine.ErrNoJob) {
		t.Fatalf("claim of another kind: err = %v, want ErrNoJob", err)
	}
	if _, _, err := h.claim("w"); err != nil {
		t.Fatalf("claim of its kind: %v", err)
	}
}

// A worker whose claim was taken over cannot close the next attempt,
// whichever closing write it tries.
func aStaleLeaseCannotCloseTheNextAttempt(t *testing.T, h *harness) {
	ctx := context.Background()
	enq := h.enqueue(h.org())

	_, zombie := h.mustClaim("w-old")
	// What a reclaim does to a worker that stopped beating.
	if err := h.q.Fail(ctx, zombie.Lease(), "stale", time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	_, current := h.mustClaim("w-new")

	writes := map[string]func() error{
		"complete": func() error {
			return h.q.Complete(ctx, zombie.Lease(), jobmachine.LogStatusSucceeded, "late", []byte(`{"late":true}`))
		},
		"fail":   func() error { return h.q.Fail(ctx, zombie.Lease(), "late", time.Now()) },
		"snooze": func() error { return h.q.Snooze(ctx, zombie.Lease(), "late", time.Now()) },
	}
	for name, write := range writes {
		if err := write(); !errors.Is(err, jobmachine.ErrLeaseLost) {
			t.Fatalf("%s with the stale lease: err = %v, want ErrLeaseLost", name, err)
		}
	}
	st := h.get(enq.ID)
	if st.Status != jobmachine.StatusRunning || st.LeaseID != current.ID || st.Attempt != 2 {
		t.Fatalf("job = %+v, want RUNNING under %s at attempt 2", st, current.ID)
	}

	if err := h.q.Complete(ctx, current.Lease(), jobmachine.LogStatusSucceeded, "done", []byte(`{"ok":true}`)); err != nil {
		t.Fatal(err)
	}
	st = h.get(enq.ID)
	if st.Status != jobmachine.StatusFinished || !strings.Contains(string(st.Result), "ok") || strings.Contains(string(st.Result), "late") {
		t.Fatalf("after complete: %+v (result %s)", st, st.Result)
	}
	if err := h.q.Complete(ctx, current.Lease(), jobmachine.LogStatusSucceeded, "again", nil); !errors.Is(err, jobmachine.ErrLeaseLost) {
		t.Fatalf("second complete: err = %v, want ErrLeaseLost", err)
	}
}

// A cancel takes the job from whoever runs it; that worker's own closing
// write then finds the lease gone and leaves the cancel in place.
func cancelWinsOverTheRunningWorker(t *testing.T, h *harness) {
	ctx := context.Background()
	enq := h.enqueue(h.org())
	_, claim := h.mustClaim("w-1")
	if err := h.q.Cancel(ctx, enq.ID); err != nil {
		t.Fatal(err)
	}
	if got := h.get(enq.ID); got.Status != jobmachine.StatusFinished {
		t.Fatalf("after cancel: %+v, want FINISHED", got)
	}
	if err := h.q.Complete(ctx, claim.Lease(), jobmachine.LogStatusSucceeded, "", nil); !errors.Is(err, jobmachine.ErrLeaseLost) {
		t.Fatalf("complete after cancel: err = %v, want ErrLeaseLost", err)
	}
	if err := h.q.Fail(ctx, claim.Lease(), "late", time.Now()); !errors.Is(err, jobmachine.ErrLeaseLost) {
		t.Fatalf("fail after cancel: err = %v, want ErrLeaseLost", err)
	}
	if got := h.get(enq.ID); got.Status != jobmachine.StatusFinished || got.Attempt != 1 {
		t.Fatalf("after the worker's writes: %+v, want the cancel untouched", got)
	}
	// A queued job can be cancelled too, and cancelling twice is a no-op.
	queued := h.enqueue(h.org())
	for i := 0; i < 2; i++ {
		if err := h.q.Cancel(ctx, queued.ID); err != nil {
			t.Fatalf("cancel %d of a queued job: %v", i, err)
		}
	}
	if _, _, err := h.claim("w-2"); !errors.Is(err, jobmachine.ErrNoJob) {
		t.Fatalf("claim after cancelling everything: err = %v, want ErrNoJob", err)
	}
}

// running counts the RUNNING jobs carrying key, by organization.
func (h *harness) running(key string) (total int, byOrg map[string]int) {
	h.t.Helper()
	jobs, err := h.q.ListByKeys(context.Background(), []string{key}, true)
	if err != nil {
		h.t.Fatal(err)
	}
	byOrg = map[string]int{}
	for _, j := range jobs {
		if j.Status == jobmachine.StatusRunning {
			total++
			byOrg[j.OrganizationID]++
		}
	}
	return total, byOrg
}

// Many claimers racing over rows that share a lock_key: at most one of
// them runs at any time.
func lockKeyIsMutualExclusionUnderConcurrency(t *testing.T, h *harness) {
	ctx := context.Background()
	org := h.org()
	listKey := "list:" + h.unique()
	const rows, claimers = 6, 12
	for i := 0; i < rows; i++ {
		h.enqueue(org, withLockKey("lock:"+h.unique()), withKeys(listKey))
	}

	var wg sync.WaitGroup
	var claimed atomic.Int32
	start := make(chan struct{})
	for i := 0; i < claimers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, _, err := h.q.Claim(ctx, fmt.Sprintf("w-%d", i), []jobmachine.Kind{h.kind})
			switch {
			case err == nil:
				claimed.Add(1)
			case !errors.Is(err, jobmachine.ErrNoJob):
				t.Errorf("claim: %v", err)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	if running, _ := h.running(listKey); claimed.Load() != 1 || running != 1 {
		t.Fatalf("claimed = %d, running = %d; want exactly one under the shared lock_key", claimed.Load(), running)
	}
	// Rows without a lock key run side by side.
	for i := 0; i < 2; i++ {
		h.enqueue(org, withKeys(listKey))
	}
	for i := 0; i < 2; i++ {
		if _, _, err := h.claim(fmt.Sprintf("free-%d", i)); err != nil {
			t.Fatalf("claim of a row without lock key: %v", err)
		}
	}
}

// Capped claims hold the caps when many claimers race: per organization and
// in total.
func claimCappedHoldsTheCapsUnderConcurrency(t *testing.T, h *harness) {
	ctx := context.Background()
	listKey := "list:" + h.unique()
	orgs := []string{h.org(), h.org(), h.org()}
	for i := 0; i < 5; i++ {
		for _, org := range orgs {
			h.enqueue(org, withKeys(listKey))
		}
	}
	caps := jobmachine.Caps{Total: 5, PerOrganization: 2}

	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			if _, _, err := h.q.ClaimCapped(ctx, fmt.Sprintf("w-%d", i), h.kind, caps); err != nil && !errors.Is(err, jobmachine.ErrNoJob) {
				t.Errorf("claim capped: %v", err)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	total, byOrg := h.running(listKey)
	for org, n := range byOrg {
		if n > caps.PerOrganization {
			t.Errorf("org %s runs %d, cap %d", org, n, caps.PerOrganization)
		}
	}
	if total != caps.Total {
		t.Fatalf("running = %d, want exactly the total cap %d", total, caps.Total)
	}
	if _, _, err := h.q.ClaimCapped(ctx, "late", h.kind, caps); !errors.Is(err, jobmachine.ErrNoJob) {
		t.Fatalf("claim over the total cap: err = %v, want ErrNoJob", err)
	}
}

func claimCappedRejectsNonPositiveCaps(t *testing.T, h *harness) {
	h.enqueue(h.org())
	for _, caps := range []jobmachine.Caps{{Total: 0, PerOrganization: 1}, {Total: 1, PerOrganization: 0}, {Total: -1, PerOrganization: -1}} {
		if _, _, err := h.q.ClaimCapped(context.Background(), "w", h.kind, caps); err == nil || errors.Is(err, jobmachine.ErrNoJob) {
			t.Fatalf("caps %+v: err = %v, want a configuration error", caps, err)
		}
	}
	if _, _, err := h.claim("w"); err != nil {
		t.Fatalf("the row was claimed by a rejected capped claim: %v", err)
	}
}

// Keys overlap: a job is found by any one of its keys, newest first, and
// never by what its payload says.
func listByKeysMatchesAnyKeyNewestFirst(t *testing.T, h *harness) {
	ctx := context.Background()
	org := h.org()
	uid := h.unique()
	ticket, project, repo := "ticket:"+uid, "project:"+uid, "repo:"+uid
	payload := func(j *jobmachine.Job) { j.Payload = []byte(`{"ticket_id":"payload-only","tickets":["payload-only"]}`) }

	oldest := h.enqueue(org, withKeys(ticket), payload)
	pause()
	middle := h.enqueue(org, withKeys(project, repo), payload)
	pause()
	newest := h.enqueue(org, withKeys(repo), payload)
	pause()
	h.enqueue(org, withKeys("ticket:other-"+uid), payload)
	h.enqueue(org, payload)

	got, err := h.q.ListByKeys(ctx, []string{ticket, repo}, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{newest.ID, middle.ID, oldest.ID}; !slices.Equal(ids(got), want) {
		t.Fatalf("got %v, want %v: any key matches, newest first", ids(got), want)
	}
	if !slices.Equal(got[1].Keys, []string{project, repo}) {
		t.Fatalf("keys read back = %v, want [%s %s]", got[1].Keys, project, repo)
	}

	for _, keys := range [][]string{nil, {}, {"ticket:payload-only"}} {
		none, err := h.q.ListByKeys(ctx, keys, false)
		if err != nil || len(none) != 0 {
			t.Fatalf("keys %v: got %v err %v, want nothing", keys, ids(none), err)
		}
	}
}

// activeOnly keeps QUEUED and RUNNING rows and drops the closed ones.
func listByKeysActiveOnly(t *testing.T, h *harness) {
	ctx := context.Background()
	org := h.org()
	key := "ticket:" + h.unique()

	running := h.enqueue(org, withKeys(key))
	if got, _ := h.mustClaim("w-1"); got.ID != running.ID {
		t.Fatalf("claim = %v, want the first job", got.ID)
	}
	pause()
	finished := h.enqueue(org, withKeys(key))
	if err := h.q.Cancel(ctx, finished.ID); err != nil {
		t.Fatal(err)
	}
	pause()
	queued := h.enqueue(org, withKeys(key))

	all, err := h.q.ListByKeys(ctx, []string{key}, false)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{queued.ID, finished.ID, running.ID}; !slices.Equal(ids(all), want) {
		t.Fatalf("all = %v, want %v", ids(all), want)
	}
	active, err := h.q.ListByKeys(ctx, []string{key}, true)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{queued.ID, running.ID}; !slices.Equal(ids(active), want) {
		t.Fatalf("active = %v, want %v: closed jobs dropped", ids(active), want)
	}
}

func enqueueRespectsClaimableAt(t *testing.T, h *harness) {
	delayed := h.enqueue(h.org(), func(j *jobmachine.Job) { j.ClaimableAt = time.Now().Add(time.Hour) })
	if _, _, err := h.claim("w"); !errors.Is(err, jobmachine.ErrNoJob) {
		t.Fatalf("claim before claimable_at: err = %v, want ErrNoJob", err)
	}
	if got := h.get(delayed.ID); got.Status != jobmachine.StatusQueued || got.ClaimableAt.Before(time.Now().Add(30*time.Minute)) {
		t.Fatalf("stored = %+v, want QUEUED keeping the caller's delay", got)
	}
	expired := h.enqueue(h.org(), func(j *jobmachine.Job) {
		past := time.Now().Add(-time.Minute)
		j.ExpiresAt = &past
	})
	if _, _, err := h.claim("w"); !errors.Is(err, jobmachine.ErrNoJob) {
		t.Fatalf("claim of an expired row (%s): err = %v, want ErrNoJob", expired.ID, err)
	}
}

func enqueueIsIdempotentWhileActive(t *testing.T, h *harness) {
	ctx := context.Background()
	org := h.org()
	key := fmt.Sprintf("%s:idem:%s", h.kind, h.unique())
	first := h.enqueue(org, func(j *jobmachine.Job) { j.Idempotency = key })
	second := h.enqueue(org, func(j *jobmachine.Job) { j.Idempotency = key })
	if first.ID == "" || first.ID != second.ID {
		t.Fatalf("enqueue should be idempotent while active, got %q vs %q", first.ID, second.ID)
	}
	if first.Status != jobmachine.StatusQueued || first.Attempt != 1 || first.MaxAttempts != jobmachine.DefaultMaxAttempts {
		t.Fatalf("enqueued = %+v, want QUEUED, attempt 1, default max attempts", first)
	}
	// Still the same job while it runs.
	h.mustClaim("w")
	if running := h.enqueue(org, func(j *jobmachine.Job) { j.Idempotency = key }); running.ID != first.ID {
		t.Fatalf("enqueue while RUNNING = %q, want %q", running.ID, first.ID)
	}
	if err := h.q.Cancel(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	if again := h.enqueue(org, func(j *jobmachine.Job) { j.Idempotency = key }); again.ID == first.ID {
		t.Fatal("enqueue after the job closed must create a new job")
	}
	if _, err := h.q.Enqueue(ctx, jobmachine.Job{Kind: h.kind}); err == nil {
		t.Fatal("enqueue without idempotency must fail")
	}
}

// Fail spends an attempt and requeues until claimableAt; the last attempt
// ends the job.
func failSpendsAttemptsAndExhausts(t *testing.T, h *harness) {
	ctx := context.Background()
	enq := h.enqueue(h.org())

	// The failure that spends the last attempt ends the job.
	for attempt := 1; attempt < enq.MaxAttempts; attempt++ {
		claimed, log := h.mustClaim("w")
		if claimed.ID != enq.ID || claimed.Attempt != attempt {
			t.Fatalf("claim %d = %+v, want %s at that attempt", attempt, claimed, enq.ID)
		}
		if err := h.q.Fail(ctx, log.Lease(), "boom", time.Now().Add(-time.Second)); err != nil {
			t.Fatal(err)
		}
		want := jobmachine.StatusQueued
		if attempt+1 >= enq.MaxAttempts {
			want = jobmachine.StatusFinished
		}
		if st := h.get(enq.ID); st.Status != want || st.Attempt != attempt+1 {
			t.Fatalf("after fail %d: %+v, want %s at attempt %d", attempt, st, want, attempt+1)
		}
	}
	if _, _, err := h.claim("w"); !errors.Is(err, jobmachine.ErrNoJob) {
		t.Fatalf("claim of an exhausted job: err = %v, want ErrNoJob", err)
	}

	// A retry waits for claimableAt.
	delayed := h.enqueue(h.org())
	_, log := h.mustClaim("w")
	if err := h.q.Fail(ctx, log.Lease(), "boom", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.claim("w"); !errors.Is(err, jobmachine.ErrNoJob) {
		t.Fatalf("claim of %s before its backoff: err = %v, want ErrNoJob", delayed.ID, err)
	}
}

// Snooze parks the job without spending an attempt.
func snoozeKeepsTheAttempt(t *testing.T, h *harness) {
	ctx := context.Background()
	enq := h.enqueue(h.org())
	_, log := h.mustClaim("w")
	if err := h.q.Snooze(ctx, log.Lease(), "waiting", time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if st := h.get(enq.ID); st.Status != jobmachine.StatusQueued || st.Attempt != 1 {
		t.Fatalf("after snooze: %+v, want QUEUED at attempt 1", st)
	}
	if _, _, err := h.claim("w"); !errors.Is(err, jobmachine.ErrNoJob) {
		t.Fatalf("claim while snoozed: err = %v, want ErrNoJob", err)
	}
	if err := h.q.Snooze(ctx, log.Lease(), "again", time.Now()); !errors.Is(err, jobmachine.ErrLeaseLost) {
		t.Fatalf("snooze with a lease that no longer holds the job: err = %v, want ErrLeaseLost", err)
	}
}

// GetByID and GetByIDs report absence without an error; TouchActivityBatch
// only moves RUNNING jobs.
func getAndTouch(t *testing.T, h *harness) {
	ctx := context.Background()
	org := h.org()
	running := h.enqueue(org)
	claimed, _ := h.mustClaim("w")
	queued := h.enqueue(org)
	missing := newUUID(t)

	if got, err := h.q.GetByID(ctx, missing); err != nil || got != nil {
		t.Fatalf("GetByID of a missing job = %v, %v; want nil, nil", got, err)
	}
	byIDs, err := h.q.GetByIDs(ctx, []string{running.ID, queued.ID, missing})
	if err != nil || len(byIDs) != 2 || byIDs[running.ID] == nil || byIDs[queued.ID] == nil {
		t.Fatalf("GetByIDs = %v, %v; want the two that exist", byIDs, err)
	}
	if empty, err := h.q.GetByIDs(ctx, nil); err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("GetByIDs(nil) = %v, %v; want an empty map", empty, err)
	}

	time.Sleep(5 * time.Millisecond)
	if err := h.q.TouchActivityBatch(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if err := h.q.TouchActivityBatch(ctx, []string{running.ID, queued.ID, missing}); err != nil {
		t.Fatal(err)
	}
	touched, untouched := h.get(running.ID), h.get(queued.ID)
	if touched.LastActivityAt == nil || !touched.LastActivityAt.After(*claimed.LastActivityAt) {
		t.Fatalf("running job: last activity %v, want after the claim's %v", touched.LastActivityAt, claimed.LastActivityAt)
	}
	if untouched.LastActivityAt != nil {
		t.Fatalf("queued job: last activity %v, want none: only RUNNING jobs are touched", untouched.LastActivityAt)
	}
}

// newUUID is an id no row has, in a shape a uuid column accepts.
func newUUID(t *testing.T) string {
	t.Helper()
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	x := hex.EncodeToString(b)
	return x[:8] + "-" + x[8:12] + "-" + x[12:16] + "-" + x[16:20] + "-" + x[20:]
}
