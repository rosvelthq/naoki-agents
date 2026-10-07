// Package memoryreaper periodically archives and removes stale memory. It is
// maintenance, never a job kind.
package memoryreaper

import (
	"context"
	"time"

	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

const (
	DefaultInterval  = time.Hour
	DefaultBatchSize = 500
	retention        = 90 * 24 * time.Hour
)

type Config struct {
	Interval  time.Duration
	BatchSize int
}

func (c Config) withDefaults() Config {
	if c.Interval <= 0 {
		c.Interval = DefaultInterval
	}
	if c.BatchSize <= 0 {
		c.BatchSize = DefaultBatchSize
	}
	return c
}

type Counts struct{ Unused, Harmful, Unlinked, Deleted int }
type Reaper struct {
	repo   output.MemoryMaintenance
	cfg    Config
	logger output.Logger
	now    func() time.Time
	tick   func(context.Context, time.Duration) bool
}

func NewReaper(repo output.MemoryMaintenance, cfg Config, logger output.Logger) *Reaper {
	if repo == nil {
		panic("memoryreaper: maintenance repository is required")
	}
	if logger == nil {
		logger = output.Discard
	}
	return &Reaper{repo: repo, cfg: cfg.withDefaults(), logger: logger, now: time.Now, tick: sleepUntilTick}
}
func (r *Reaper) Run(ctx context.Context) {
	r.logger.Log(domainlog.NewInfo("memory reaper starting", domainlog.Fields("interval", r.cfg.Interval)))
	for {
		if !r.tick(ctx, r.cfg.Interval) {
			return
		}
		counts, err := r.SweepOnce(ctx)
		if err != nil {
			r.logger.Log(domainlog.NewError("memory reaper sweep failed", domainlog.Field("err", err)))
		} else {
			r.logger.Log(domainlog.NewInfo("memory reaper sweep complete", domainlog.Fields("unused", counts.Unused, "harmful", counts.Harmful, "unlinked", counts.Unlinked, "deleted", counts.Deleted)))
		}
	}
}
func (r *Reaper) SweepOnce(ctx context.Context) (Counts, error) {
	cutoff := r.now().Add(-retention)
	var c Counts
	var err error
	if c.Unused, err = r.repo.ArchiveUnused(ctx, cutoff, r.cfg.BatchSize); err != nil {
		return c, err
	}
	if c.Harmful, err = r.repo.ArchiveHarmful(ctx, r.cfg.BatchSize); err != nil {
		return c, err
	}
	if c.Unlinked, err = r.repo.ArchiveUnlinked(ctx, r.cfg.BatchSize); err != nil {
		return c, err
	}
	c.Deleted, err = r.repo.DeleteArchived(ctx, cutoff, r.cfg.BatchSize)
	return c, err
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
