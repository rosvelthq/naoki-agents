package workers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

// PoolConfig tunes the pool's loop. Zero values get sane defaults. The
// number of goroutines is no longer a pool-wide knob — each registered
// [Handler] declares its own size at Register time so a slow kind cannot
// starve a fast one.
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
	return c
}

// Pool drains [output.JobQueue] with a dedicated goroutine group per
// registered [Handler]. Each group calls Claim filtered to its own kind,
// so a backlog of slow-kind jobs can't block fast-kind progress.
//
// The pool is safe to construct without handlers, but Run will return
// immediately if none are registered (nothing to claim).
type Pool struct {
	queue    output.JobQueue
	cfg      PoolConfig
	logger   *slog.Logger
	handlers map[job.Kind]handlerEntry

	// sleep is overrideable in tests so the loop can be exercised
	// without real waits.
	sleep func(context.Context, time.Duration)
}

type handlerEntry struct {
	h    Handler
	size int
}

// NewPool returns a pool with no handlers registered. A nil logger
// defaults to [slog.Default].
func NewPool(queue output.JobQueue, cfg PoolConfig, logger *slog.Logger) *Pool {
	if logger == nil {
		logger = slog.Default()
	}
	return &Pool{
		queue:    queue,
		cfg:      cfg.withDefaults(),
		logger:   logger,
		handlers: map[job.Kind]handlerEntry{},
		sleep:    contextSleep,
	}
}

// Register adds a handler with `size` dedicated goroutines. Size ≤ 0
// defaults to 1. Calling Register twice for the same kind replaces the
// previous entry — composition root behavior, not a runtime knob, so
// last-write-wins is fine.
func (p *Pool) Register(h Handler, size int) {
	if size <= 0 {
		size = 1
	}
	p.handlers[h.Kind()] = handlerEntry{h: h, size: size}
}

// Run blocks until ctx is cancelled, spinning each kind's goroutines.
// Total goroutine count is the sum of Register sizes.
func (p *Pool) Run(ctx context.Context) {
	if len(p.handlers) == 0 {
		p.logger.Warn("worker pool started with no registered handlers; nothing to claim")
		return
	}

	total := 0
	for _, e := range p.handlers {
		total += e.size
	}
	p.logger.Info("worker pool starting", "total_workers", total, "kinds", p.describeKinds())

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
	p.logger.Info("worker pool stopped")
}

func (p *Pool) describeKinds() []string {
	out := make([]string, 0, len(p.handlers))
	for k, e := range p.handlers {
		out = append(out, fmt.Sprintf("%s:%d", k, e.size))
	}
	return out
}

func (p *Pool) loop(ctx context.Context, workerID string, kind job.Kind, h Handler) {
	kinds := []job.Kind{kind}
	for {
		if err := ctx.Err(); err != nil {
			return
		}
		j, err := p.queue.Claim(ctx, workerID, kinds)
		if err != nil {
			if errors.Is(err, output.ErrNoJob) {
				p.sleep(ctx, p.cfg.IdleBackoff)
				continue
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return
			}
			p.logger.Error("claim failed", "worker", workerID, "kind", string(kind), "err", err)
			p.sleep(ctx, p.cfg.ErrorBackoff)
			continue
		}
		p.process(ctx, workerID, j, h)
	}
}

func (p *Pool) process(ctx context.Context, workerID string, j job.Job, h Handler) {
	logger := p.logger.With("worker", workerID, "job_id", j.ID, "kind", string(j.Kind), "attempt", j.Attempt)

	logger.Info("job claimed")
	result, runErr := h.Handle(ctx, j)

	// Cancellation: if the handler *itself* reported cancellation we
	// assume [output.JobQueue.Cancel] already moved the row terminal —
	// don't resurrect it. We intentionally do NOT check ctx.Err() here:
	// a shutdown that cancels mid-handler after a clean Handle return
	// should still get a best-effort terminal write (Complete may fail,
	// which is logged and ignored).
	if errors.Is(runErr, context.Canceled) {
		logger.Info("job cancelled mid-run")
		return
	}

	if runErr != nil {
		if IsCrashClass(runErr) {
			logger.Warn("crash-class failure; job will be retried", "err", runErr)
			if err := p.queue.Fail(ctx, j.ID, runErr.Error()); err != nil {
				logTerminalWriteErr(logger, "queue.Fail returned error", ctx, err)
			}
			return
		}
		logger.Warn("tool-class failure; marking job Failed", "err", runErr)
		if err := p.queue.Complete(ctx, j.ID, job.StatusFailed, runErr.Error()); err != nil {
			logTerminalWriteErr(logger, "queue.Complete returned error", ctx, err)
		}
		return
	}

	// No error → handler returned a HandlerResult. Validate Status and
	// write the terminal row. An invalid Status is a programming bug,
	// not a queue problem; we still record Failed so the row doesn't
	// get re-claimed.
	status := result.Status
	switch status {
	case job.StatusSucceeded, job.StatusFailed:
	default:
		logger.Error("handler returned invalid HandlerResult.Status; recording Failed",
			"status", string(status))
		_ = p.queue.Complete(ctx, j.ID, job.StatusFailed,
			fmt.Sprintf("invalid handler result status %q", status))
		return
	}
	if err := p.queue.Complete(ctx, j.ID, status, result.Note); err != nil {
		logTerminalWriteErr(logger, "queue.Complete returned error", ctx, err)
		return
	}
	logger.Info("job completed", "status", string(status))
}

// logTerminalWriteErr logs a failed terminal write at Error level during
// normal operation, but at Debug when the context is already cancelled —
// those errors are expected on shutdown (the DB conn is closing) and are
// not actionable.
func logTerminalWriteErr(logger *slog.Logger, msg string, ctx context.Context, err error) {
	if ctx.Err() != nil {
		logger.Debug(msg, "err", err, "ctx_err", ctx.Err())
		return
	}
	logger.Error(msg, "err", err)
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
