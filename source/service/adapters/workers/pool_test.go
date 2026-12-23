package workers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/job"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

type recordedTerminal struct {
	ID     string
	Status job.LogStatus
	Note   string
	Lease  job.Lease
}

type fakeQueue struct {
	mu        sync.Mutex
	jobs      []job.Job
	claimErr  error // one-shot
	completes []recordedTerminal
	fails     []recordedTerminal
	snoozes   []recordedTerminal
}

// Claim honors the kind filter so per-kind goroutines only see their
// own jobs — matches the real Postgres behavior and lets tests assert
// isolation between handler groups.
func (q *fakeQueue) Claim(_ context.Context, _ string, kinds []job.Kind) (job.Job, job.JobLog, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.claimErr != nil {
		err := q.claimErr
		q.claimErr = nil
		return job.Job{}, job.JobLog{}, err
	}
	for i, j := range q.jobs {
		if len(kinds) == 0 || containsKind(kinds, j.Kind) {
			q.jobs = append(q.jobs[:i], q.jobs[i+1:]...)
			j.Status = job.StatusRunning
			logEntry := job.JobLog{ID: "log-" + j.ID, JobID: j.ID, Status: job.LogStatusRunning, LockedBy: "worker", Attempt: j.Attempt, StartedAt: time.Now()}
			return j, logEntry, nil
		}
	}
	return job.Job{}, job.JobLog{}, output.ErrNoJob
}
func (q *fakeQueue) ClaimCapped(context.Context, string, job.Kind, job.Caps) (job.Job, job.JobLog, error) {
	return job.Job{}, job.JobLog{}, output.ErrNoJob
}

func containsKind(ks []job.Kind, k job.Kind) bool {
	for _, x := range ks {
		if x == k {
			return true
		}
	}
	return false
}

func (q *fakeQueue) Enqueue(context.Context, job.Job) (job.Job, error) { panic("unused") }
func (q *fakeQueue) Complete(_ context.Context, lease job.Lease, s job.LogStatus, note string, _ json.RawMessage) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.completes = append(q.completes, recordedTerminal{ID: lease.JobID, Status: s, Note: note, Lease: lease})
	return nil
}
func (q *fakeQueue) Fail(_ context.Context, lease job.Lease, note string, _ time.Time) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.fails = append(q.fails, recordedTerminal{ID: lease.JobID, Note: note, Lease: lease})
	return nil
}
func (q *fakeQueue) Snooze(_ context.Context, lease job.Lease, note string, _ time.Time) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.snoozes = append(q.snoozes, recordedTerminal{ID: lease.JobID, Note: note, Lease: lease})
	return nil
}
func (q *fakeQueue) Cancel(context.Context, string) error                          { return nil }
func (q *fakeQueue) ListByKeys(context.Context, []string, bool) ([]job.Job, error) { return nil, nil }
func (q *fakeQueue) GetByID(context.Context, string) (*job.Job, error)             { panic("unused") }
func (q *fakeQueue) GetByIDs(context.Context, []string) (map[string]*job.Job, error) {
	return map[string]*job.Job{}, nil
}
func (q *fakeQueue) TouchActivityBatch(context.Context, []string) error { return nil }

type executionClaimQueue struct {
	fakeQueue
	claimCappedCalls atomic.Int32
	claimCalls       atomic.Int32
}

func (q *executionClaimQueue) Claim(_ context.Context, _ string, kinds []job.Kind) (job.Job, job.JobLog, error) {
	q.claimCalls.Add(1)
	return q.fakeQueue.Claim(context.Background(), "", kinds)
}
func (q *executionClaimQueue) ClaimCapped(_ context.Context, _ string, kind job.Kind, caps job.Caps) (job.Job, job.JobLog, error) {
	q.claimCappedCalls.Add(1)
	if kind != job.KindExecution || caps != (job.Caps{Total: 3, PerOrganization: 2}) {
		return job.Job{}, job.JobLog{}, output.ErrNoJob
	}
	return q.fakeQueue.Claim(context.Background(), "", []job.Kind{job.KindExecution})
}

var _ output.JobQueue = (*executionClaimQueue)(nil)

// stubHandler records calls and lets tests control the return.
type stubHandler struct {
	kind   job.Kind
	result interfaces.WorkerHandlerResult
	err    error
	calls  atomic.Int32
	onCall func(j job.Job)
}

func (h *stubHandler) Kind() job.Kind { return h.kind }
func (h *stubHandler) IsHandleable(_ context.Context, _ job.Job) (interfaces.WorkerReadyResult, error) {
	return interfaces.WorkerReadyResult{Pass: true}, nil
}
func (h *stubHandler) Handle(_ context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	h.calls.Add(1)
	if h.onCall != nil {
		h.onCall(j)
	}
	return h.result, h.err
}

func TestPool_ExecutionUsesClaimCapped(t *testing.T) {
	q := &executionClaimQueue{fakeQueue: fakeQueue{jobs: []job.Job{
		{ID: "x-1", Kind: job.KindExecution},
	}}}

	h := &stubHandler{kind: job.KindExecution, result: interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded}}

	ctx, cancel := context.WithCancel(context.Background())
	h.onCall = func(job.Job) { cancel() }

	p := NewPool(q, PoolConfig{
		IdleBackoff:                   time.Millisecond,
		ExecutionTotalCount:           3,
		ExecutionPerOrganizationCount: 2,
	}, nil, nil)
	p.Register(h, 1)
	p.sleep = func(context.Context, time.Duration) {}
	p.Run(ctx)

	if q.claimCappedCalls.Load() != 1 {
		t.Errorf("ClaimCapped calls = %d, want 1", q.claimCappedCalls.Load())
	}
	if q.claimCalls.Load() != 0 {
		t.Errorf("generic Claim calls = %d, want 0", q.claimCalls.Load())
	}
}

func TestPool_DispatchesBasedOnKind(t *testing.T) {
	q := &fakeQueue{jobs: []job.Job{
		{ID: "j-1", Kind: job.KindEvaluation},
	}}

	evalHandler := &stubHandler{kind: job.KindEvaluation, result: interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded}}
	execHandler := &stubHandler{kind: job.KindExecution}

	ctx, cancel := context.WithCancel(context.Background())
	evalHandler.onCall = func(job.Job) { cancel() }

	p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond}, nil, nil)
	p.Register(evalHandler, 1)
	p.Register(execHandler, 1)
	p.sleep = func(context.Context, time.Duration) {}

	p.Run(ctx)

	if evalHandler.calls.Load() != 1 {
		t.Errorf("eval handler calls = %d, want 1", evalHandler.calls.Load())
	}
	if execHandler.calls.Load() != 0 {
		t.Errorf("execution handler was called for an EVALUATION job")
	}
	if len(q.completes) != 1 || q.completes[0].Status != job.LogStatusSucceeded {
		t.Errorf("completes = %+v, want [{j-1 Succeeded}]", q.completes)
	}
}

// TestPool_IsolatesKindBacklog proves that a flood of slow-kind jobs
// does not starve a fast kind — each handler has its own goroutines.
func TestPool_IsolatesKindBacklog(t *testing.T) {
	q := &fakeQueue{jobs: []job.Job{
		{ID: "e-1", Kind: job.KindEvaluation},
		{ID: "e-2", Kind: job.KindEvaluation},
		{ID: "e-3", Kind: job.KindEvaluation},
		{ID: "x-1", Kind: job.KindExecution},
	}}

	slow := &stubHandler{kind: job.KindEvaluation, result: interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded}}
	fast := &stubHandler{kind: job.KindExecution, result: interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded}}

	ctx, cancel := context.WithCancel(context.Background())
	// Cancel once the execution job has been served — proves the fast
	// kind did NOT wait for the evaluation backlog to drain.
	fast.onCall = func(job.Job) { cancel() }
	// Block evaluation workers so the backlog lingers for the duration.
	slow.onCall = func(job.Job) { <-ctx.Done() }

	p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond}, nil, nil)
	p.Register(slow, 1)
	p.Register(fast, 1)
	p.sleep = func(context.Context, time.Duration) {}
	p.Run(ctx)

	if fast.calls.Load() != 1 {
		t.Errorf("fast kind starved: calls = %d, want 1", fast.calls.Load())
	}
}

func TestPool_HonorsHandlerResultFailed(t *testing.T) {
	q := &fakeQueue{jobs: []job.Job{{ID: "j-2", Kind: job.KindEvaluation}}}
	h := &stubHandler{kind: job.KindEvaluation, result: interfaces.WorkerHandlerResult{Status: job.LogStatusFailed, Note: "apply: rejected"}}

	ctx, cancel := context.WithCancel(context.Background())
	h.onCall = func(job.Job) { cancel() }

	p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond}, nil, nil)
	p.Register(h, 1)
	p.sleep = func(context.Context, time.Duration) {}
	p.Run(ctx)

	if len(q.completes) != 1 || q.completes[0].Status != job.LogStatusFailed || q.completes[0].Note != "apply: rejected" {
		t.Errorf("completes = %+v, want [{j-2 Failed apply: rejected}]", q.completes)
	}
	if len(q.fails) != 0 {
		t.Errorf("handler-declared Failed must not enqueue; fails = %v", q.fails)
	}
}

func TestPool_CrashClassErrorTriggersFail(t *testing.T) {
	q := &fakeQueue{jobs: []job.Job{{ID: "j-crash", Kind: job.KindEvaluation}}}
	h := &stubHandler{kind: job.KindEvaluation, err: output.ErrRuntimeUnavailable}

	ctx, cancel := context.WithCancel(context.Background())
	h.onCall = func(job.Job) { cancel() }

	p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond}, nil, nil)
	p.Register(h, 1)
	p.sleep = func(context.Context, time.Duration) {}
	p.Run(ctx)

	if len(q.fails) != 1 || q.fails[0].ID != "j-crash" {
		t.Errorf("fails = %+v, want [{j-crash}]", q.fails)
	}
	if len(q.completes) != 0 {
		t.Errorf("crash-class must call Fail, not Complete; completes = %v", q.completes)
	}
}

func TestPool_ToolErrorCompletesFailed(t *testing.T) {
	q := &fakeQueue{jobs: []job.Job{{ID: "j-tool", Kind: job.KindEvaluation}}}
	h := &stubHandler{kind: job.KindEvaluation, err: errors.New("llm: empty completion")}

	ctx, cancel := context.WithCancel(context.Background())
	h.onCall = func(job.Job) { cancel() }

	p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond}, nil, nil)
	p.Register(h, 1)
	p.sleep = func(context.Context, time.Duration) {}
	p.Run(ctx)

	if len(q.completes) != 1 || q.completes[0].Status != job.LogStatusFailed {
		t.Errorf("completes = %+v, want [{j-tool Failed}]", q.completes)
	}
	if len(q.fails) != 0 {
		t.Errorf("tool-class must not Fail; fails = %v", q.fails)
	}
}

// A deploy cancels the worker mid-run. The job goes back without spending an
// attempt: ENVIRONMENT_BOOT has one, and a Fail here finished it for good.
func TestPool_ShutdownRequeuesWithoutSpendingAttempt(t *testing.T) {
	q := &fakeQueue{jobs: []job.Job{{ID: "j-cancel", Kind: job.KindEnvironmentBoot}}}
	h := &stubHandler{kind: job.KindEnvironmentBoot, err: context.Canceled}

	ctx, cancel := context.WithCancel(context.Background())
	h.onCall = func(job.Job) { cancel() }

	p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond}, nil, nil)
	p.Register(h, 1)
	p.sleep = func(context.Context, time.Duration) {}
	p.Run(ctx)

	if len(q.snoozes) != 1 || q.snoozes[0].ID != "j-cancel" {
		t.Errorf("snoozes = %+v, want [{j-cancel}]", q.snoozes)
	}
	if len(q.fails) != 0 || len(q.completes) != 0 {
		t.Errorf("shutdown must Snooze, not Fail or Complete; fails = %v completes = %v", q.fails, q.completes)
	}
}

// A handler that reports context.Canceled while the worker is still running
// was not interrupted by a shutdown: it keeps spending attempts.
func TestPool_CancelledJobWithoutShutdownFailsForRetry(t *testing.T) {
	q := &fakeQueue{jobs: []job.Job{{ID: "j-cancel", Kind: job.KindEvaluation}}}
	h := &stubHandler{kind: job.KindEvaluation, err: context.Canceled}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	h.onCall = func(job.Job) { close(done) }

	p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond}, nil, nil)
	p.Register(h, 1)
	p.sleep = func(context.Context, time.Duration) {}
	go p.Run(ctx)
	<-done
	deadline := time.Now().Add(2 * time.Second)
	for {
		q.mu.Lock()
		n := len(q.fails) + len(q.snoozes)
		q.mu.Unlock()
		if n > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	cancel()

	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.fails) != 1 || q.fails[0].ID != "j-cancel" {
		t.Errorf("fails = %+v, want [{j-cancel}]", q.fails)
	}
	if len(q.snoozes) != 0 {
		t.Errorf("no shutdown, so no Snooze; snoozes = %v", q.snoozes)
	}
}

func TestPool_EmptyQueueBacksOff(t *testing.T) {
	q := &fakeQueue{}
	h := &stubHandler{kind: job.KindEvaluation}

	p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond}, nil, nil)
	p.Register(h, 1)

	var slept atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	p.sleep = func(context.Context, time.Duration) {
		if slept.Add(1) >= 2 {
			cancel()
		}
	}
	p.Run(ctx)

	if slept.Load() < 2 {
		t.Errorf("expected at least 2 idle backoffs, got %d", slept.Load())
	}
}

func TestPool_ClaimErrorBacksOff(t *testing.T) {
	q := &fakeQueue{claimErr: errors.New("db down")}
	h := &stubHandler{kind: job.KindEvaluation}

	p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond, ErrorBackoff: time.Millisecond}, nil, nil)
	p.Register(h, 1)

	var slept atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	p.sleep = func(context.Context, time.Duration) {
		if slept.Add(1) >= 1 {
			cancel()
		}
	}
	p.Run(ctx)

	if slept.Load() == 0 {
		t.Error("expected backoff sleep after claim error")
	}
}

// Every write that closes a claim carries the lease the claim returned, so
// the queue can refuse it once the claim is gone.
func TestPool_ClosingWritesCarryTheClaimLease(t *testing.T) {
	cases := map[string]struct {
		h    *stubHandler
		seen func(q *fakeQueue) []recordedTerminal
	}{
		"complete": {&stubHandler{kind: job.KindEvaluation, result: interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded}},
			func(q *fakeQueue) []recordedTerminal { return q.completes }},
		"fail": {&stubHandler{kind: job.KindEvaluation, err: output.ErrInfrastructure},
			func(q *fakeQueue) []recordedTerminal { return q.fails }},
		"snooze": {&stubHandler{kind: job.KindEvaluation, err: ErrBlocked},
			func(q *fakeQueue) []recordedTerminal { return q.snoozes }},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			q := &fakeQueue{jobs: []job.Job{{ID: "j-lease", Kind: job.KindEvaluation}}}
			ctx, cancel := context.WithCancel(context.Background())
			tc.h.onCall = func(job.Job) { cancel() }
			p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond}, nil, nil)
			p.Register(tc.h, 1)
			p.sleep = func(context.Context, time.Duration) {}
			p.Run(ctx)

			got := tc.seen(q)
			want := job.Lease{JobID: "j-lease", ID: "log-j-lease"}
			if len(got) != 1 || got[0].Lease != want {
				t.Fatalf("writes = %+v, want one with lease %+v", got, want)
			}
		})
	}
}

type lostLeaseQueue struct{ fakeQueue }

func (q *lostLeaseQueue) Complete(context.Context, job.Lease, job.LogStatus, string, json.RawMessage) error {
	return fmt.Errorf("complete job j-lost: %w", output.ErrLeaseLost)
}

type levelLogger struct {
	mu     sync.Mutex
	levels []domainlog.Level
}

func (l *levelLogger) With(func(domainlog.Unknown) domainlog.Unknown) output.Logger { return l }
func (l *levelLogger) Log(w domainlog.Writable) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.levels = append(l.levels, domainlog.GetLevel(w))
}

// A claim that a cancel or a later claim took over is not a failure of the
// worker: the pool says so at Info and does not raise an error.
func TestPool_LostLeaseIsNotAnError(t *testing.T) {
	q := &lostLeaseQueue{fakeQueue{jobs: []job.Job{{ID: "j-lost", Kind: job.KindEvaluation}}}}
	h := &stubHandler{kind: job.KindEvaluation, result: interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded}}
	ctx, cancel := context.WithCancel(context.Background())
	h.onCall = func(job.Job) { cancel() }
	logger := &levelLogger{}
	p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond}, logger, nil)
	p.Register(h, 1)
	p.sleep = func(context.Context, time.Duration) {}
	p.Run(ctx)

	logger.mu.Lock()
	defer logger.mu.Unlock()
	for _, l := range logger.levels {
		if l == domainlog.LevelError {
			t.Fatalf("levels = %v, want no ERROR for a lost lease", logger.levels)
		}
	}
	if h.calls.Load() != 1 {
		t.Fatalf("handler calls = %d, want 1", h.calls.Load())
	}
}
