package evaluation

import (
	"context"
	"errors"
	"time"

	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

// Defaults tuned for plan-04: the evaluation pipeline usually finishes in
// under a minute, so 10 minutes is deep in "something has gone wrong"
// territory. Tighten once observability exists.
const (
	DefaultInterval = 60 * time.Second
	DefaultReapAge  = 10 * time.Minute
)

// Config tunes the reaper loop.
type ReaperConfig struct {
	// Interval between sweeps. Zero → DefaultInterval.
	Interval time.Duration
	// ReapAge is the minimum container age eligible for forced removal.
	// Zero → DefaultReapAge.
	ReapAge time.Duration
}

func (c ReaperConfig) withDefaults() ReaperConfig {
	if c.Interval <= 0 {
		c.Interval = DefaultInterval
	}
	if c.ReapAge <= 0 {
		c.ReapAge = DefaultReapAge
	}
	return c
}

// Reaper sweeps leaked evaluation containers and their workspace dirs.
type Reaper struct {
	rt     output.ContainerRuntime
	cfg    ReaperConfig
	logger output.Logger
	now    func() time.Time
	tick   func(context.Context, time.Duration) bool
}

// NewReaper returns a Reaper backed by rt. A nil logger discards output.
func NewReaper(rt output.ContainerRuntime, cfg ReaperConfig, logger output.Logger) *Reaper {
	if logger == nil {
		logger = output.Discard
	}
	return &Reaper{
		rt:     rt,
		cfg:    cfg.withDefaults(),
		logger: logger,
		now:    time.Now,
		tick:   sleepUntilTick,
	}
}

// Run blocks until ctx is cancelled. A single goroutine is enough: sweeps
// are idempotent and cheap, and the reaper has no per-job state.
func (r *Reaper) Run(ctx context.Context) {
	r.logger.Log(domainlog.NewInfo("reaper starting",
		domainlog.Fields("interval", r.cfg.Interval, "reap_age", r.cfg.ReapAge)))
	for {
		if !r.tick(ctx, r.cfg.Interval) {
			return
		}
		if err := r.sweepOnce(ctx); err != nil {
			r.logger.Log(domainlog.NewError("reaper sweep failed", domainlog.Field("err", err)))
		}
	}
}

// sweepOnce does one pass of the reap cycle.
func (r *Reaper) sweepOnce(ctx context.Context) error {
	containers, err := r.rt.List(ctx, map[string]string{"naoki.phase": "evaluation"})
	if err != nil {
		return err
	}
	now := r.now()
	for _, c := range containers {
		age := now.Sub(c.CreatedAt)
		jobID := c.Labels["naoki.job_id"]
		if age < r.cfg.ReapAge {
			r.logger.Log(domainlog.NewWarn("evaluation container still alive after worker should have exited — watching",
				domainlog.Fields("container_id", c.ID, "job_id", jobID, "age", age.Round(time.Second))))
			continue
		}
		r.logger.Log(domainlog.NewWarn("reaping leaked evaluation container",
			domainlog.Fields("container_id", c.ID, "job_id", jobID, "age", age.Round(time.Second))))
		if err := r.rt.Remove(ctx, c.ID); err != nil && !errors.Is(err, output.ErrContainerNotFound) {
			r.logger.Log(domainlog.NewError("remove failed",
				domainlog.Fields("container_id", c.ID, "err", err)))
		}
	}
	return nil
}

// sleepUntilTick waits either d or until ctx cancels, and reports whether
// the caller should continue looping. Isolated for tests.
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
