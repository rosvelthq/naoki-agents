package evaluation

import (
	"context"
	"errors"
	"time"

	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

const (
	DefaultInterval = 60 * time.Second
	DefaultReapAge  = 10 * time.Minute
)

// Config tunes the reaper loop.
type ReaperConfig struct {
	Interval time.Duration
	ReapAge  time.Duration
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

// Reaper sweeps leaked evaluation environments and orphan job networks.
type Reaper struct {
	provider output.EnvironmentsProvider
	cfg      ReaperConfig
	logger   output.Logger
	now      func() time.Time
	tick     func(context.Context, time.Duration) bool
}

// NewReaper returns a Reaper backed by provider. A nil logger discards output.
func NewReaper(provider output.EnvironmentsProvider, cfg ReaperConfig, logger output.Logger) *Reaper {
	if logger == nil {
		logger = output.Discard
	}
	return &Reaper{
		provider: provider,
		cfg:      cfg.withDefaults(),
		logger:   logger,
		now:      time.Now,
		tick:     sleepUntilTick,
	}
}

// Run blocks until ctx is cancelled.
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

var reaperPhases = []string{
	"evaluation",
	"execution",
	"repository-initialization",
	"smoke",
}

func (r *Reaper) sweepOnce(ctx context.Context) error {
	now := r.now()
	for _, phase := range reaperPhases {
		envs, err := r.provider.List(ctx, map[string]string{"naoki.phase": phase})
		if err != nil {
			return err
		}
		for _, c := range envs {
			age := now.Sub(c.CreatedAt)
			jobID := c.Labels["naoki.job_id"]
			if age < r.cfg.ReapAge {
				if phase == "evaluation" {
					r.logger.Log(domainlog.NewWarn("evaluation environment still alive after worker should have exited — watching",
						domainlog.Fields("environment_id", c.ID, "job_id", jobID, "age", age.Round(time.Second))))
				}
				continue
			}
			r.logger.Log(domainlog.NewWarn("reaping leaked environment",
				domainlog.Fields("environment_id", c.ID, "job_id", jobID, "phase", phase, "age", age.Round(time.Second))))
			if err := r.provider.Remove(ctx, c.ID); err != nil && !errors.Is(err, output.ErrEnvironmentNotFound) {
				r.logger.Log(domainlog.NewError("remove failed",
					domainlog.Fields("environment_id", c.ID, "phase", phase, "err", err)))
			}
		}
	}
	if err := r.provider.PruneOrphanJobNetworks(ctx); err != nil {
		r.logger.Log(domainlog.NewError("reaper network prune failed", domainlog.Field("err", err)))
	}
	return nil
}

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
