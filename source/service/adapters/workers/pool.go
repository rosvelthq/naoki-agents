package workers

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
	"unicode/utf8"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobclaim"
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

	// ExecutionTotalCount is the instance-wide RUNNING cap passed to
	// [output.JobQueue.ClaimCapped]. Capped claim is used only when both this and
	// ExecutionPerOrganizationCount are > 0; otherwise execution falls back to
	// uncapped Claim.
	ExecutionTotalCount int

	// ExecutionPerOrganizationCount is the per-org RUNNING cap for execution
	// workers. See ExecutionTotalCount: both must be > 0 to enable capped claim.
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

// Run blocks until ctx is cancelled, spinning each kind's goroutines.
func (p *Pool) Run(ctx context.Context) {
	if len(p.handlers) == 0 {
		p.logger.Log(domainlog.NewWarn("worker pool started with no registered handlers; nothing to claim"))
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
		var logEntry job.JobLog
		var err error
		if kind == job.KindExecution &&
			p.cfg.ExecutionTotalCount > 0 && p.cfg.ExecutionPerOrganizationCount > 0 {
			j, logEntry, err = p.queue.ClaimCapped(ctx, workerID, kind, job.Caps{
				Total:           p.cfg.ExecutionTotalCount,
				PerOrganization: p.cfg.ExecutionPerOrganizationCount,
			})
		} else {
			j, logEntry, err = p.queue.Claim(ctx, workerID, kinds)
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
		p.process(jobclaim.WithJobLog(ctx, logEntry), workerID, j, logEntry.Lease(), h)
	}
}

func (p *Pool) process(ctx context.Context, workerID string, j job.Job, lease job.Lease, h interfaces.WorkerHandler) {
	logger := p.logger.With(domainlog.Fields(
		"worker", workerID, "job_id", j.ID, "kind", string(j.Kind), "attempt", j.Attempt))

	logger.Log(domainlog.NewInfo("job claimed"))

	defer func() {
		if r := recover(); r != nil {
			panicErr := fmt.Errorf("worker panic: %v", r)
			logger.Log(domainlog.NewError("worker panic; requeueing job",
				domainlog.Field("err", panicErr.Error())))
			writeCtx, cancel := terminalWriteCtx()
			defer cancel()
			if err := p.queue.Fail(writeCtx, lease, panicErr.Error(), time.Now().Add(5*time.Minute)); err != nil {
				logTerminalWriteErr(logger, "queue.Fail after panic returned error", writeCtx, err)
			}
		}
	}()

	// Pre-check: check readiness before Handle.
	rr, err := h.IsHandleable(ctx, j)
	if err != nil {
		logger.Log(domainlog.NewWarn("IsHandleable returned error; marking job Failed",
			domainlog.Field("err", err.Error())))
		_ = p.queue.Complete(ctx, lease, job.LogStatusFailed, err.Error(), nil)
		return
	}
	if !rr.Pass {
		switch rr.BlockKind {
		case interfaces.WorkerBlockMinor:
			claimableAt := time.Now().Add(rr.SnoozeDuration)
			logger.Log(domainlog.NewInfo("job snoozed",
				domainlog.Fields("reason", rr.Reason, "claimable_at", claimableAt)))
			if err := p.queue.Snooze(ctx, lease, rr.Reason, claimableAt); err != nil {
				logTerminalWriteErr(logger, "queue.Snooze returned error", ctx, err)
			}
			return
		case interfaces.WorkerBlockCritical:
			logger.Log(domainlog.NewWarn("job marked unworkable",
				domainlog.Field("reason", rr.Reason)))
			if err := p.queue.Complete(ctx, lease, job.LogStatusUnworkable, rr.Reason, nil); err != nil {
				logTerminalWriteErr(logger, "queue.Complete returned error", ctx, err)
			}
			return
		}
	}

	p.workerActivity.Touch(ctx, j.ID)
	stopHeartbeat := p.startJobHeartbeat(ctx, j.ID)
	defer stopHeartbeat()
	result, runErr := h.Handle(ctx, j)

	// Queue writes must not use the worker ctx: SIGTERM cancels it, and
	// ExecContext then aborts before RUNNING can move to QUEUED/FINISHED.
	writeCtx, writeCancel := terminalWriteCtx()
	defer writeCancel()

	// Worker/process cancel (ECS drain, SIGTERM) is not [output.JobQueue.Cancel].
	// The job did nothing wrong, so it goes back without spending an attempt:
	// single-attempt kinds (ENVIRONMENT_BOOT) were otherwise FINISHED by every
	// deploy that landed mid-run, leaving their environment half set up. Snooze
	// is a no-op if Cancel already FINISHED the row (the lease no longer holds).
	if errors.Is(runErr, context.Canceled) && ctx.Err() != nil {
		logger.Log(domainlog.NewInfo("job interrupted by worker shutdown; requeueing"))
		if err := p.queue.Snooze(writeCtx, lease, "interrupted by worker shutdown", time.Now()); err != nil {
			logTerminalWriteErr(logger, "queue.Snooze returned error", writeCtx, err)
		}
		return
	}
	if errors.Is(runErr, context.Canceled) {
		logger.Log(domainlog.NewInfo("job cancelled mid-run; requeueing"))
		if err := p.queue.Fail(writeCtx, lease, runErr.Error(), time.Now()); err != nil {
			logTerminalWriteErr(logger, "queue.Fail returned error", writeCtx, err)
		}
		return
	}

	if runErr != nil {
		// ErrBlocked is the legacy path for handlers that haven't migrated
		// to IsHandleable. Snooze instead of consuming an attempt.
		if errors.Is(runErr, ErrBlocked) {
			logger.Log(domainlog.NewInfo("job blocked; snoozing",
				domainlog.Field("err", runErr)))
			if err := p.queue.Snooze(writeCtx, lease, runErr.Error(), time.Now().Add(5*time.Minute)); err != nil {
				logTerminalWriteErr(logger, "queue.Snooze returned error", writeCtx, err)
			}
			return
		}
		if interfaces.IsWorkerCrashClass(runErr) {
			logger.Log(domainlog.NewWarn("crash-class failure; job will be retried",
				domainlog.Field("err", runErr)))
			if err := p.queue.Fail(writeCtx, lease, runErr.Error(), time.Now().Add(5*time.Minute)); err != nil {
				logTerminalWriteErr(logger, "queue.Fail returned error", writeCtx, err)
			}
			return
		}
		logger.Log(domainlog.NewWarn("tool-class failure; marking job Failed",
			domainlog.Field("err", runErr)))
		if err := p.queue.Complete(writeCtx, lease, job.LogStatusFailed, runErr.Error(), nil); err != nil {
			logTerminalWriteErr(logger, "queue.Complete returned error", writeCtx, err)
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
		_ = p.queue.Complete(writeCtx, lease, job.LogStatusFailed,
			fmt.Sprintf("invalid handler result status %q", logStatus), nil)
		return
	}
	if err := p.queue.Complete(writeCtx, lease, logStatus, result.Note, result.Result); err != nil {
		logTerminalWriteErr(logger, "queue.Complete returned error", writeCtx, err)
		return
	}
	if note := truncateLogNote(result.Note); note != "" {
		logger.Log(domainlog.NewInfo("job completed",
			domainlog.Fields("status", string(logStatus), "note", note)))
	} else {
		logger.Log(domainlog.NewInfo("job completed", domainlog.Field("status", string(logStatus))))
	}
}

func terminalWriteCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

// logTerminalWriteErr logs a failed terminal write at Error level during
// normal operation, but at Debug when the context is already cancelled.
func logTerminalWriteErr(logger output.Logger, msg string, ctx context.Context, err error) {
	if errors.Is(err, output.ErrLeaseLost) {
		logger.Log(domainlog.NewInfo("job no longer held by this claim; nothing written",
			domainlog.Fields("write", msg, "err", err.Error())))
		return
	}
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
