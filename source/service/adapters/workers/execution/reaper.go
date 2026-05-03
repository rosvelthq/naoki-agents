package execution

import (
	"context"
	"time"

	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

// EXECUTION reaper defaults. The lock window is much longer than
// EVALUATION's because a single attempt can legitimately run for tens
// of minutes (loop wall-clock cap is 30m by default).
const (
	DefaultReaperInterval = 5 * time.Minute
	DefaultReaperTimeout  = 60 * time.Minute
)

// LockExpiredNote is written to the attempt row's stopped_reason note
// when the reaper aborts a stale RUNNING row. Useful for log filters.
const LockExpiredNote = "reaper: lock_expired"

// ReaperConfig tunes the reaper loop.
type ReaperConfig struct {
	// Interval between sweeps. Zero → DefaultReaperInterval.
	Interval time.Duration
	// Timeout is the maximum wall time a RUNNING row may remain in that
	// state before the reaper flips it to Aborted. Zero →
	// DefaultReaperTimeout. Should match (or exceed) the loop's
	// MaxWallClock plus a margin for setup + teardown.
	Timeout time.Duration
}

func (c ReaperConfig) withDefaults() ReaperConfig {
	if c.Interval <= 0 {
		c.Interval = DefaultReaperInterval
	}
	if c.Timeout <= 0 {
		c.Timeout = DefaultReaperTimeout
	}
	return c
}

// Reaper sweeps stale RUNNING rows in `ticket_executions` and flips them
// to Aborted with `stopped_reason = Cancelled`. The signal a worker
// crashed mid-run: the lock-equivalent (the RUNNING row) never got
// transitioned because apply never ran.
type Reaper struct {
	executions output.TicketExecutionRepository
	cfg        ReaperConfig
	logger     output.Logger
	now        func() time.Time
	tick       func(context.Context, time.Duration) bool
}

// NewReaper returns a Reaper with the given config. A nil logger discards output.
func NewReaper(executions output.TicketExecutionRepository, cfg ReaperConfig, logger output.Logger) *Reaper {
	if logger == nil {
		logger = output.Discard
	}
	return &Reaper{
		executions: executions,
		cfg:        cfg.withDefaults(),
		logger:     logger,
		now:        time.Now,
		tick:       sleepUntilTick,
	}
}

// Run blocks until ctx is cancelled. One goroutine is enough: sweeps are
// idempotent and cheap.
func (r *Reaper) Run(ctx context.Context) {
	r.logger.Log(domainlog.NewInfo("execution reaper starting",
		domainlog.Fields("interval", r.cfg.Interval, "timeout", r.cfg.Timeout)))
	for {
		if !r.tick(ctx, r.cfg.Interval) {
			return
		}
		if err := r.sweepOnce(ctx); err != nil {
			r.logger.Log(domainlog.NewError("execution reaper sweep failed", domainlog.Field("err", err)))
		}
	}
}

// sweepOnce performs one pass: list RUNNING rows older than the
// timeout, flip each one to Aborted with stopped_reason=Cancelled.
func (r *Reaper) sweepOnce(ctx context.Context) error {
	cutoff := r.now().Add(-r.cfg.Timeout)
	stale, err := r.executions.ListRunningStartedBefore(ctx, cutoff)
	if err != nil {
		return err
	}
	for _, att := range stale {
		completed := r.now()
		att.Status = ticketexecution.StatusAborted
		att.StoppedReason = ticketexecution.StoppedReasonCancelled
		att.CompletedAt = &completed
		if err := r.executions.Update(ctx, att); err != nil {
			r.logger.Log(domainlog.NewError("execution reaper update failed",
				domainlog.Fields("attempt_id", att.ID, "ticket_id", att.TicketID, "err", err)))
			continue
		}
		r.logger.Log(domainlog.NewWarn("execution reaper aborted stale RUNNING attempt",
			domainlog.Fields(
				"attempt_id", att.ID, "ticket_id", att.TicketID, "job_id", att.JobID,
				"started_at", att.StartedAt, "note", LockExpiredNote)))
	}
	return nil
}

// sleepUntilTick mirrors the evaluation reaper helper.
func sleepUntilTick(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		d = time.Second
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
