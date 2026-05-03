package workers

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

type recordedTerminal struct {
	ID     string
	Status job.Status
	Note   string
}

type fakeQueue struct {
	mu        sync.Mutex
	jobs      []job.Job
	claimErr  error // one-shot
	completes []recordedTerminal
	fails     []recordedTerminal
}

// Claim honors the kind filter so per-kind goroutines only see their
// own jobs — matches the real Postgres behavior and lets tests assert
// isolation between handler groups.
func (q *fakeQueue) Claim(_ context.Context, _ string, kinds []job.Kind) (job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.claimErr != nil {
		err := q.claimErr
		q.claimErr = nil
		return job.Job{}, err
	}
	for i, j := range q.jobs {
		if len(kinds) == 0 || containsKind(kinds, j.Kind) {
			q.jobs = append(q.jobs[:i], q.jobs[i+1:]...)
			j.Status = job.StatusRunning
			return j, nil
		}
	}
	return job.Job{}, output.ErrNoJob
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
func (q *fakeQueue) Complete(_ context.Context, id string, s job.Status, note string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.completes = append(q.completes, recordedTerminal{ID: id, Status: s, Note: note})
	return nil
}
func (q *fakeQueue) Fail(_ context.Context, id, note string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.fails = append(q.fails, recordedTerminal{ID: id, Note: note})
	return nil
}
func (q *fakeQueue) Cancel(context.Context, string) error                      { return nil }
func (q *fakeQueue) ListByTicketID(context.Context, string) ([]job.Job, error)  { return nil, nil }
func (q *fakeQueue) GetByID(context.Context, string) (*job.Job, error)           { panic("unused") }
func (q *fakeQueue) Redrive(context.Context, string, bool, bool) error           { panic("unused") }
func (q *fakeQueue) ListRedriveable(context.Context, int) ([]string, error)      { panic("unused") }

// stubHandler records calls and lets tests control the return.
type stubHandler struct {
	kind   job.Kind
	result HandlerResult
	err    error
	calls  atomic.Int32
	onCall func(j job.Job)
}

func (h *stubHandler) Kind() job.Kind { return h.kind }
func (h *stubHandler) Handle(_ context.Context, j job.Job) (HandlerResult, error) {
	h.calls.Add(1)
	if h.onCall != nil {
		h.onCall(j)
	}
	return h.result, h.err
}

func TestPool_DispatchesBasedOnKind(t *testing.T) {
	q := &fakeQueue{jobs: []job.Job{
		{ID: "j-1", Kind: job.KindEvaluation},
	}}

	evalHandler := &stubHandler{kind: job.KindEvaluation, result: HandlerResult{Status: job.StatusSucceeded}}
	execHandler := &stubHandler{kind: job.KindExecution}

	ctx, cancel := context.WithCancel(context.Background())
	evalHandler.onCall = func(job.Job) { cancel() }

	p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond}, nil)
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
	if len(q.completes) != 1 || q.completes[0].Status != job.StatusSucceeded {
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

	slow := &stubHandler{kind: job.KindEvaluation, result: HandlerResult{Status: job.StatusSucceeded}}
	fast := &stubHandler{kind: job.KindExecution, result: HandlerResult{Status: job.StatusSucceeded}}

	ctx, cancel := context.WithCancel(context.Background())
	// Cancel once the execution job has been served — proves the fast
	// kind did NOT wait for the evaluation backlog to drain.
	fast.onCall = func(job.Job) { cancel() }
	// Block evaluation workers so the backlog lingers for the duration.
	slow.onCall = func(job.Job) { <-ctx.Done() }

	p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond}, nil)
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
	h := &stubHandler{kind: job.KindEvaluation, result: HandlerResult{Status: job.StatusFailed, Note: "apply: rejected"}}

	ctx, cancel := context.WithCancel(context.Background())
	h.onCall = func(job.Job) { cancel() }

	p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond}, nil)
	p.Register(h, 1)
	p.sleep = func(context.Context, time.Duration) {}
	p.Run(ctx)

	if len(q.completes) != 1 || q.completes[0].Status != job.StatusFailed || q.completes[0].Note != "apply: rejected" {
		t.Errorf("completes = %+v, want [{j-2 Failed apply: rejected}]", q.completes)
	}
	if len(q.fails) != 0 {
		t.Errorf("handler-declared Failed must not re-enqueue; fails = %v", q.fails)
	}
}

func TestPool_CrashClassErrorTriggersFail(t *testing.T) {
	q := &fakeQueue{jobs: []job.Job{{ID: "j-crash", Kind: job.KindEvaluation}}}
	h := &stubHandler{kind: job.KindEvaluation, err: output.ErrRuntimeUnavailable}

	ctx, cancel := context.WithCancel(context.Background())
	h.onCall = func(job.Job) { cancel() }

	p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond}, nil)
	p.Register(h, 1)
	p.sleep = func(context.Context, time.Duration) {}
	p.Run(ctx)

	if len(q.fails) != 1 || q.fails[0].ID != "j-crash" {
		t.Errorf("fails = %+v, want [{j-crash}]", q.fails)
	}
	if len(q.completes) != 0 {
		t.Errorf("crash-class must re-enqueue, not Complete; completes = %v", q.completes)
	}
}

func TestPool_ToolErrorCompletesFailed(t *testing.T) {
	q := &fakeQueue{jobs: []job.Job{{ID: "j-tool", Kind: job.KindEvaluation}}}
	h := &stubHandler{kind: job.KindEvaluation, err: errors.New("llm: empty completion")}

	ctx, cancel := context.WithCancel(context.Background())
	h.onCall = func(job.Job) { cancel() }

	p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond}, nil)
	p.Register(h, 1)
	p.sleep = func(context.Context, time.Duration) {}
	p.Run(ctx)

	if len(q.completes) != 1 || q.completes[0].Status != job.StatusFailed {
		t.Errorf("completes = %+v, want [{j-tool Failed}]", q.completes)
	}
	if len(q.fails) != 0 {
		t.Errorf("tool-class must not re-enqueue; fails = %v", q.fails)
	}
}

func TestPool_CancelledJobSkipsTerminalWrite(t *testing.T) {
	q := &fakeQueue{jobs: []job.Job{{ID: "j-cancel", Kind: job.KindEvaluation}}}
	h := &stubHandler{kind: job.KindEvaluation, err: context.Canceled}

	ctx, cancel := context.WithCancel(context.Background())
	h.onCall = func(job.Job) { cancel() }

	p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond}, nil)
	p.Register(h, 1)
	p.sleep = func(context.Context, time.Duration) {}
	p.Run(ctx)

	if len(q.completes) != 0 || len(q.fails) != 0 {
		t.Errorf("cancelled job must not write terminal state: completes=%v fails=%v", q.completes, q.fails)
	}
}

func TestPool_EmptyQueueBacksOff(t *testing.T) {
	q := &fakeQueue{}
	h := &stubHandler{kind: job.KindEvaluation}

	p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond}, nil)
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

	p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond, ErrorBackoff: time.Millisecond}, nil)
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
