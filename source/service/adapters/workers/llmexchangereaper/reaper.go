// Package llmexchangereaper performs the retention sweep for an ephemeral
// debugging trace store. The table holds assembled system prompts and raw model
// answers; expires_at only hides a row from reads, so without this loop rows
// live forever and the store stops being ephemeral.
package llmexchangereaper

import (
	"context"
	"time"

	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

const DefaultInterval = 10 * time.Minute

type Config struct {
	Interval time.Duration
}

func (c Config) withDefaults() Config {
	if c.Interval <= 0 {
		c.Interval = DefaultInterval
	}
	return c
}

type Reaper struct {
	sweeper output.LLMExchangeSweeper
	cfg     Config
	logger  output.Logger
	tick    func(context.Context, time.Duration) bool
}

func NewReaper(sweeper output.LLMExchangeSweeper, cfg Config, logger output.Logger) *Reaper {
	if sweeper == nil {
		panic("llmexchangereaper: sweeper is required")
	}
	if logger == nil {
		logger = output.Discard
	}
	return &Reaper{
		sweeper: sweeper,
		cfg:     cfg.withDefaults(),
		logger:  logger,
		tick:    sleepUntilTick,
	}
}

func (r *Reaper) Run(ctx context.Context) {
	r.logger.Log(domainlog.NewInfo("llm exchange reaper starting",
		domainlog.Field("interval", r.cfg.Interval)))
	for {
		if !r.tick(ctx, r.cfg.Interval) {
			return
		}
		if _, err := r.SweepOnce(ctx); err != nil {
			r.logger.Log(domainlog.NewError("llm exchange reaper sweep failed", domainlog.Field("err", err)))
		}
	}
}

func (r *Reaper) SweepOnce(ctx context.Context) (int64, error) {
	deleted, err := r.sweeper.DeleteExpired(ctx)
	if err != nil {
		return deleted, err
	}
	if deleted > 0 {
		r.logger.Log(domainlog.NewInfo("llm exchange reaper deleted expired exchanges",
			domainlog.Field("count", deleted)))
	}
	return deleted, nil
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
