// Package llmusagereaper closes stale in-progress LLM usage turns after a
// process crash. It is a periodic, idempotent background loop (not a job kind).
package llmusagereaper

import (
	"context"
	"time"

	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

const (
	DefaultInterval  = time.Minute
	DefaultReapAge   = 30 * time.Minute
	DefaultBatchSize = 100
)

type Config struct {
	Interval  time.Duration
	ReapAge   time.Duration
	BatchSize int
}

func (c Config) withDefaults() Config {
	if c.Interval <= 0 {
		c.Interval = DefaultInterval
	}
	if c.ReapAge <= 0 {
		c.ReapAge = DefaultReapAge
	}
	if c.BatchSize <= 0 {
		c.BatchSize = DefaultBatchSize
	}
	return c
}

type Reaper struct {
	repo   output.LLMUsageRepository
	cfg    Config
	logger output.Logger
	now    func() time.Time
	tick   func(context.Context, time.Duration) bool
}

func NewReaper(repo output.LLMUsageRepository, cfg Config, logger output.Logger) *Reaper {
	if repo == nil {
		panic("llmusagereaper: repository is required")
	}
	if logger == nil {
		logger = output.Discard
	}
	return &Reaper{
		repo:   repo,
		cfg:    cfg.withDefaults(),
		logger: logger,
		now:    time.Now,
		tick:   sleepUntilTick,
	}
}

func (r *Reaper) Run(ctx context.Context) {
	r.logger.Log(domainlog.NewInfo("llm usage reaper starting",
		domainlog.Fields("interval", r.cfg.Interval, "reap_age", r.cfg.ReapAge)))
	for {
		if !r.tick(ctx, r.cfg.Interval) {
			return
		}
		if recovered, err := r.SweepOnce(ctx); err != nil {
			r.logger.Log(domainlog.NewError("llm usage reaper sweep failed", domainlog.Field("err", err)))
		} else if recovered > 0 {
			r.logger.Log(domainlog.NewInfo("llm usage reaper recovered turns", domainlog.Field("count", recovered)))
		}
	}
}

func (r *Reaper) SweepOnce(ctx context.Context) (int, error) {
	return r.repo.RecoverOpenTurns(ctx, r.now().Add(-r.cfg.ReapAge), r.cfg.BatchSize)
}

func sleepUntilTick(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
