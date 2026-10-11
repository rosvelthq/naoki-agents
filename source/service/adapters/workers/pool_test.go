package workers

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

type recordedTerminal struct {
	ID     string
	Status job.LogStatus
	Note   string
}

type fakeQueue struct {
	mu         sync.Mutex
	jobs       []job.Job
	running    map[string]*job.Job
	claimErr   error // one-shot
	completes  []recordedTerminal
	fails      []recordedTerminal
	snoozes    []recordedTerminal
}

// Claim honors the kind filter so per-kind goroutines only see their
// own jobs — matches the real Postgres behavior and lets tests assert
// isolation between handler groups.
func (q *fakeQueue) Claim(_ context.Context, _ string, kinds []job.Kind) (job.Job, job.JobLog, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.running == nil {
		q.running = map[string]*job.Job{}
	}
	if q.claimErr != nil {
		err := q.claimErr
		q.claimErr = nil
		return job.Job{}, job.JobLog{}, err
	}
	for i, j := range q.jobs {
		if len(kinds) == 0 || containsKind(kinds, j.Kind) {
			q.jobs = append(q.jobs[:i], q.jobs[i+1:]...)
			j.Status = job.StatusRunning
			cp := j
			q.running[j.ID] = &cp
			logEntry := job.JobLog{ID: "log-" + j.ID, JobID: j.ID, Status: job.LogStatusRunning, LockedBy: "worker", Attempt: j.Attempt, StartedAt: time.Now()}
			return j, logEntry, nil
		}
	}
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
func (q *fakeQueue) Complete(_ context.Context, id string, s job.LogStatus, note string, _ json.RawMessage) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.completes = append(q.completes, recordedTerminal{ID: id, Status: s, Note: note})
	return nil
}
func (q *fakeQueue) Fail(_ context.Context, id, note string, _ time.Time) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.fails = append(q.fails, recordedTerminal{ID: id, Note: note})
	return nil
}
func (q *fakeQueue) Snooze(_ context.Context, id, note string, _ time.Time) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.snoozes = append(q.snoozes, recordedTerminal{ID: id, Note: note})
	return nil
}
func (q *fakeQueue) Cancel(_ context.Context, id string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if j, ok := q.running[id]; ok {
		j.Status = job.StatusFinished
	}
	return nil
}
func (q *fakeQueue) ListByTicketID(context.Context, string) ([]job.Job, error) { return nil, nil }
func (q *fakeQueue) ListActiveByProjectID(context.Context, string) ([]job.Job, error) {
	return nil, nil
}
func (q *fakeQueue) GetByID(_ context.Context, id string) (*job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if j, ok := q.running[id]; ok {
		cp := *j
		return &cp, nil
	}
	return nil, nil
}
func (q *fakeQueue) GetByIDs(context.Context, []string) (map[string]*job.Job, error) {
	return map[string]*job.Job{}, nil
}
func (q *fakeQueue) TouchActivityBatch(context.Context, []string) error      { return nil }

type executionClaimQueue struct {
	fakeQueue
	claimExecutionCalls atomic.Int32
	claimCalls          atomic.Int32
}

func (q *executionClaimQueue) Claim(_ context.Context, _ string, kinds []job.Kind) (job.Job, job.JobLog, error) {
	q.claimCalls.Add(1)
	return q.fakeQueue.Claim(context.Background(), "", kinds)
}

func (q *executionClaimQueue) ClaimExecution(_ context.Context, _ string, perOrgCap, totalCap int) (job.Job, job.JobLog, error) {
	q.claimExecutionCalls.Add(1)
	if perOrgCap != 2 || totalCap != 3 {
		return job.Job{}, job.JobLog{}, output.ErrNoJob
	}
	return q.fakeQueue.Claim(context.Background(), "", []job.Kind{job.KindExecution})
}

var _ output.JobQueue = (*executionClaimQueue)(nil)
var _ output.ExecutionJobClaimer = (*executionClaimQueue)(nil)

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

func TestPool_ExecutionRequiresClaimerWhenCapped(t *testing.T) {
	q := &fakeQueue{jobs: []job.Job{{ID: "x-1", Kind: job.KindExecution}}}
	h := &stubHandler{kind: job.KindExecution}

	p := NewPool(q, PoolConfig{
		ExecutionTotalCount:           2,
		ExecutionPerOrganizationCount: 1,
	}, nil, nil)
	p.Register(h, 1)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	p.Run(ctx)

	if h.calls.Load() != 0 {
		t.Errorf("pool must not run execution workers without ExecutionJobClaimer; calls = %d", h.calls.Load())
	}
}

func TestPool_ExecutionUsesClaimExecution(t *testing.T) {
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

	if q.claimExecutionCalls.Load() != 1 {
		t.Errorf("ClaimExecution calls = %d, want 1", q.claimExecutionCalls.Load())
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

func TestPool_CancelledJobSkipsTerminalWrite(t *testing.T) {
	q := &fakeQueue{jobs: []job.Job{{ID: "j-cancel", Kind: job.KindEvaluation}}}
	h := &stubHandler{kind: job.KindEvaluation, err: context.Canceled}

	ctx, cancel := context.WithCancel(context.Background())
	h.onCall = func(job.Job) { cancel() }

	p := NewPool(q, PoolConfig{IdleBackoff: time.Millisecond}, nil, nil)
	p.Register(h, 1)
	p.sleep = func(context.Context, time.Duration) {}
	p.Run(ctx)

	if len(q.completes) != 0 || len(q.fails) != 0 {
		t.Errorf("cancelled job must not write terminal state: completes=%v fails=%v", q.completes, q.fails)
	}
}

func TestPool_QueueCancelPropagatesToHandlerContext(t *testing.T) {
	q := &fakeQueue{jobs: []job.Job{{ID: "j-block", Kind: job.KindEvaluation}}}
	started := make(chan struct{})
	finished := make(chan struct{})
	bh := &blockingHandler{kind: job.KindEvaluation, started: started, finished: finished}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p := NewPool(q, PoolConfig{
		IdleBackoff:        time.Millisecond,
		CancelPollInterval: 5 * time.Millisecond,
	}, nil, nil)
	p.Register(bh, 1)
	p.sleep = func(context.Context, time.Duration) {}

	done := make(chan struct{})
	go func() {
		p.Run(ctx)
		close(done)
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("handler did not start")
	}
	if err := q.Cancel(context.Background(), "j-block"); err != nil {
		t.Fatalf("Cancel: %v", err)
	}

	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("handler did not observe cancel via ctx")
	}
	cancel()
	<-done
	if !errors.Is(bh.gotErr, context.Canceled) {
		t.Fatalf("gotErr=%v want context.Canceled", bh.gotErr)
	}
}

type blockingHandler struct {
	kind     job.Kind
	started  chan struct{}
	finished chan struct{}
	gotErr   error
	once     sync.Once
}

func (h *blockingHandler) Kind() job.Kind { return h.kind }
func (h *blockingHandler) IsHandleable(context.Context, job.Job) (interfaces.WorkerReadyResult, error) {
	return interfaces.WorkerReadyResult{Pass: true}, nil
}
func (h *blockingHandler) Handle(ctx context.Context, _ job.Job) (interfaces.WorkerHandlerResult, error) {
	h.once.Do(func() { close(h.started) })
	<-ctx.Done()
	h.gotErr = ctx.Err()
	close(h.finished)
	return interfaces.WorkerHandlerResult{}, ctx.Err()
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
