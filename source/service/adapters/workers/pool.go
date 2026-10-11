package workers

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
	"unicode/utf8"

	"naokiagents/service/core/application/interfaces"
	workeractivitylib "naokiagents/service/core/application/library/workeractivity"
	"naokiagents/service/core/domain/job"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

// maxLoggedNoteRunes caps handler result notes on the job_completed line.
const maxLoggedNoteRunes = 512

func truncateLogNote(s string) string {
	if s == "" {
		return ""
	}
	if utf8.RuneCountInString(s) <= maxLoggedNoteRunes {
		return s
	}
	r := []rune(s)
	return string(r[:maxLoggedNoteRunes]) + "…"
}

// PoolConfig tunes the pool's loop. Zero values get sane defaults.
type PoolConfig struct {
	// WorkerID is the base identifier recorded on the queue row at Claim
	// time. Goroutines suffix "-<kind>-<n>" so each has a distinct ID.
	// Default "naoki-worker".
	WorkerID string

	// IdleBackoff is how long a worker sleeps after a Claim returns
	// [output.ErrNoJob]. Default 2s.
	IdleBackoff time.Duration

	// ErrorBackoff is how long a worker sleeps after a Claim returns
	// an unexpected error. Default 5s.
	ErrorBackoff time.Duration

	// ActivityHeartbeatInterval is how often in-job heartbeats touch worker activity.
	// Default [workeractivitylib.DefaultFlushInterval].
	ActivityHeartbeatInterval time.Duration

	// CancelPollInterval is how often a running handler watches the queue
	// for an external Cancel (job already FINISHED). Default 1s.
	CancelPollInterval time.Duration

	// ExecutionTotalCount is the instance-wide RUNNING cap passed to
	// [output.ExecutionJobClaimer.ClaimExecution]. Zero disables capped claim.
	ExecutionTotalCount int

	// ExecutionPerOrganizationCount is the per-org RUNNING cap for execution
	// workers. Zero disables capped claim.
	ExecutionPerOrganizationCount int
}

func (c PoolConfig) withDefaults() PoolConfig {
	if c.WorkerID == "" {
		c.WorkerID = "naoki-worker"
	}
	if c.IdleBackoff <= 0 {
		c.IdleBackoff = 2 * time.Second
	}
	if c.ErrorBackoff <= 0 {
		c.ErrorBackoff = 5 * time.Second
	}
	if c.ActivityHeartbeatInterval <= 0 {
		c.ActivityHeartbeatInterval = workeractivitylib.DefaultFlushInterval
	}
	if c.CancelPollInterval <= 0 {
		c.CancelPollInterval = time.Second
	}
	return c
}

// Pool drains [output.JobQueue] with a dedicated goroutine group per
// registered [interfaces.WorkerHandler]. Each group calls Claim filtered to its own kind,
// so a backlog of slow-kind jobs can't block fast-kind progress.
type Pool struct {
	queue          output.JobQueue
	cfg            PoolConfig
	logger         output.Logger
	workerActivity interfaces.WorkerActivityService
	handlers       map[job.Kind]handlerEntry

	// sleep is overrideable in tests so the loop can be exercised
	// without real waits.
	sleep func(context.Context, time.Duration)
}

type handlerEntry struct {
	h    interfaces.WorkerHandler
	size int
}

// NewPool starts with no handlers registered. A nil logger discards output.
func NewPool(queue output.JobQueue, cfg PoolConfig, logger output.Logger, workerActivity interfaces.WorkerActivityService) *Pool {
	if logger == nil {
		logger = output.Discard
	}
	if workerActivity == nil {
		workerActivity = workeractivitylib.Noop
	}
	return &Pool{
		queue:          queue,
		cfg:            cfg.withDefaults(),
		logger:         logger,
		workerActivity: workerActivity,
		handlers:       map[job.Kind]handlerEntry{},
		sleep:          contextSleep,
	}
}

// Register adds a handler with `size` dedicated goroutines. Size ≤ 0
// defaults to 1.
func (p *Pool) Register(h interfaces.WorkerHandler, size int) {
	if size <= 0 {
		size = 1
	}
	p.handlers[h.Kind()] = handlerEntry{h: h, size: size}
}

func (p *Pool) validateExecutionClaimer() error {
	entry, ok := p.handlers[job.KindExecution]
	if !ok || entry.size == 0 {
		return nil
	}
	if p.cfg.ExecutionTotalCount <= 0 || p.cfg.ExecutionPerOrganizationCount <= 0 {
		return nil
	}
	if _, ok := p.queue.(output.ExecutionJobClaimer); !ok {
		return fmt.Errorf("execution workers with caps require queue implementing ExecutionJobClaimer")
	}
	return nil
}

// Run blocks until ctx is cancelled, spinning each kind's goroutines.
func (p *Pool) Run(ctx context.Context) {
	if len(p.handlers) == 0 {
		p.logger.Log(domainlog.NewWarn("worker pool started with no registered handlers; nothing to claim"))
		return
	}
	if err := p.validateExecutionClaimer(); err != nil {
		p.logger.Log(domainlog.NewError("worker pool configuration invalid",
			domainlog.Field("err", err.Error())))
		return
	}

	total := 0
	for _, e := range p.handlers {
		total += e.size
	}
	p.logger.Log(domainlog.NewInfo("worker pool starting",
		domainlog.Fields("total_workers", total, "kinds", p.describeKinds())))

	var wg sync.WaitGroup
	for kind, entry := range p.handlers {
		for i := 0; i < entry.size; i++ {
			wg.Add(1)
			workerID := fmt.Sprintf("%s-%s-%d", p.cfg.WorkerID, kind, i)
			h := entry.h
			k := kind
			go func() {
				defer wg.Done()
				p.loop(ctx, workerID, k, h)
			}()
		}
	}
	wg.Wait()
	p.logger.Log(domainlog.NewInfo("worker pool stopped"))
}

func (p *Pool) describeKinds() []string {
	out := make([]string, 0, len(p.handlers))
	for k, e := range p.handlers {
		out = append(out, fmt.Sprintf("%s:%d", k, e.size))
	}
	return out
}

func (p *Pool) loop(ctx context.Context, workerID string, kind job.Kind, h interfaces.WorkerHandler) {
	kinds := []job.Kind{kind}
	for {
		if err := ctx.Err(); err != nil {
			return
		}
		var j job.Job
		var err error
		if kind == job.KindExecution &&
			p.cfg.ExecutionTotalCount > 0 && p.cfg.ExecutionPerOrganizationCount > 0 {
			eq := p.queue.(output.ExecutionJobClaimer)
			j, _, err = eq.ClaimExecution(ctx, workerID, p.cfg.ExecutionPerOrganizationCount, p.cfg.ExecutionTotalCount)
		} else {
			j, _, err = p.queue.Claim(ctx, workerID, kinds)
		}
		if err != nil {
			if errors.Is(err, output.ErrNoJob) {
				p.sleep(ctx, p.cfg.IdleBackoff)
				continue
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return
			}
			p.logger.Log(domainlog.NewError("claim failed",
				domainlog.Fields("worker", workerID, "kind", string(kind), "err", err.Error())))
			p.sleep(ctx, p.cfg.ErrorBackoff)
			continue
		}
		p.process(ctx, workerID, j, h)
	}
}

func (p *Pool) process(ctx context.Context, workerID string, j job.Job, h interfaces.WorkerHandler) {
	logger := p.logger.With(domainlog.Fields(
		"worker", workerID, "job_id", j.ID, "kind", string(j.Kind), "attempt", j.Attempt))

	logger.Log(domainlog.NewInfo("job claimed"))

	// Pre-check: check readiness before Handle.
	rr, err := h.IsHandleable(ctx, j)
	if err != nil {
		logger.Log(domainlog.NewWarn("IsHandleable returned error; marking job Failed",
			domainlog.Field("err", err.Error())))
		_ = p.queue.Complete(ctx, j.ID, job.LogStatusFailed, err.Error(), nil)
		return
	}
	if !rr.Pass {
		switch rr.BlockKind {
		case interfaces.WorkerBlockMinor:
			claimableAt := time.Now().Add(rr.SnoozeDuration)
			logger.Log(domainlog.NewInfo("job snoozed",
				domainlog.Fields("reason", rr.Reason, "claimable_at", claimableAt)))
			if err := p.queue.Snooze(ctx, j.ID, rr.Reason, claimableAt); err != nil {
				logTerminalWriteErr(logger, "queue.Snooze returned error", ctx, err)
			}
			return
		case interfaces.WorkerBlockCritical:
			logger.Log(domainlog.NewWarn("job marked unworkable",
				domainlog.Field("reason", rr.Reason)))
			if err := p.queue.Complete(ctx, j.ID, job.LogStatusUnworkable, rr.Reason, nil); err != nil {
				logTerminalWriteErr(logger, "queue.Complete returned error", ctx, err)
			}
			return
		}
	}

	p.workerActivity.Touch(ctx, j.ID)
	stopHeartbeat := p.startJobHeartbeat(ctx, j.ID)
	defer stopHeartbeat()

	jobCtx, stopCancelWatch := p.watchJobCancel(ctx, j.ID)
	defer stopCancelWatch()
	result, runErr := h.Handle(jobCtx, j)

	// Cancellation: if the handler *itself* reported cancellation we
	// assume [output.JobQueue.Cancel] already moved the row terminal —
	// don't resurrect it.
	if errors.Is(runErr, context.Canceled) {
		logger.Log(domainlog.NewInfo("job cancelled mid-run"))
		return
	}

	if runErr != nil {
		// ErrBlocked is the legacy path for handlers that haven't migrated
		// to IsHandleable. Snooze instead of consuming an attempt.
		if errors.Is(runErr, ErrBlocked) {
			logger.Log(domainlog.NewInfo("job blocked; snoozing",
				domainlog.Field("err", runErr)))
			if err := p.queue.Snooze(ctx, j.ID, runErr.Error(), time.Now().Add(5*time.Minute)); err != nil {
				logTerminalWriteErr(logger, "queue.Snooze returned error", ctx, err)
			}
			return
		}
		if interfaces.IsWorkerCrashClass(runErr) {
			logger.Log(domainlog.NewWarn("crash-class failure; job will be retried",
				domainlog.Field("err", runErr)))
			if err := p.queue.Fail(ctx, j.ID, runErr.Error(), time.Now().Add(5*time.Minute)); err != nil {
				logTerminalWriteErr(logger, "queue.Fail returned error", ctx, err)
			}
			return
		}
		logger.Log(domainlog.NewWarn("tool-class failure; marking job Failed",
			domainlog.Field("err", runErr)))
		if err := p.queue.Complete(ctx, j.ID, job.LogStatusFailed, runErr.Error(), nil); err != nil {
			logTerminalWriteErr(logger, "queue.Complete returned error", ctx, err)
		}
		return
	}

	// No error → handler returned WorkerHandlerResult.
	logStatus := result.Status
	switch logStatus {
	case job.LogStatusSucceeded, job.LogStatusFailed, job.LogStatusUnworkable:
	default:
		logger.Log(domainlog.NewError("handler returned invalid WorkerHandlerResult.Status; recording Failed",
			domainlog.Field("status", string(logStatus))))
		_ = p.queue.Complete(ctx, j.ID, job.LogStatusFailed,
			fmt.Sprintf("invalid handler result status %q", logStatus), nil)
		return
	}
	if err := p.queue.Complete(ctx, j.ID, logStatus, result.Note, result.Result); err != nil {
		logTerminalWriteErr(logger, "queue.Complete returned error", ctx, err)
		return
	}
	if note := truncateLogNote(result.Note); note != "" {
		logger.Log(domainlog.NewInfo("job completed",
			domainlog.Fields("status", string(logStatus), "note", note)))
	} else {
		logger.Log(domainlog.NewInfo("job completed", domainlog.Field("status", string(logStatus))))
	}
}

// logTerminalWriteErr logs a failed terminal write at Error level during
// normal operation, but at Debug when the context is already cancelled.

func logTerminalWriteErr(logger output.Logger, msg string, ctx context.Context, err error) {
	if ctx.Err() != nil {
		logger.Log(domainlog.NewDebug(msg, domainlog.Fields("err", err.Error(), "ctx_err", ctx.Err())))
		return
	}
	logger.Log(domainlog.NewError(msg, domainlog.Field("err", err.Error())))
}

func contextSleep(ctx context.Context, d time.Duration) {
	if d <= 0 {
		return
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

func (p *Pool) startJobHeartbeat(ctx context.Context, jobID string) (stop func()) {
	done := make(chan struct{})
	var once sync.Once
	go func() {
		ticker := time.NewTicker(p.cfg.ActivityHeartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-done:
				return
			case <-ticker.C:
				p.workerActivity.Touch(ctx, jobID)
			}
		}
	}()
	return func() { once.Do(func() { close(done) }) }
}

// watchJobCancel returns a child context cancelled when the job row is no
// longer RUNNING (e.g. [output.JobQueue.Cancel] flipped it to FINISHED).
// Handlers that respect ctx.Done() stop mid-run instead of ignoring DB cancel.
func (p *Pool) watchJobCancel(parent context.Context, jobID string) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	var once sync.Once
	stop := func() { once.Do(func() { close(done); cancel() }) }
	go func() {
		ticker := time.NewTicker(p.cfg.CancelPollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-done:
				return
			case <-ticker.C:
				j, err := p.queue.GetByID(parent, jobID)
				if err != nil || j == nil {
					continue
				}
				if j.Status != job.StatusRunning {
					cancel()
					return
				}
			}
		}
	}()
	return ctx, stop
}
