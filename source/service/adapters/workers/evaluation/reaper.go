package evaluation

import (
	"context"
	"errors"
	"strings"
	"time"

	"naokiagents/service/core/domain/job"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

const (
	DefaultInterval = 60 * time.Second
	DefaultReapAge  = time.Hour
)

// jobLookup is the minimal job-queue surface the reaper needs.
type jobLookup interface {
	GetByIDs(ctx context.Context, jobIDs []string) (map[string]*job.Job, error)
}

// Config tunes the reaper loop.
type ReaperConfig struct {
	Interval time.Duration
	// ReapAge is the max worker inactivity before a container is reaped
	// (heartbeat stale age). Containers without naoki.job_id fall back to
	// container CreatedAt for the same threshold.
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

// Reaper sweeps leaked worker environments and orphan job networks.
type Reaper struct {
	provider output.EnvironmentsProvider
	jobs     jobLookup
	cfg      ReaperConfig
	logger   output.Logger
	now      func() time.Time
	tick     func(context.Context, time.Duration) bool
}

// NewReaper returns a Reaper backed by provider. jobs may be nil (CreatedAt-only
// fallback for containers with naoki.job_id). A nil logger discards output.
func NewReaper(provider output.EnvironmentsProvider, jobs jobLookup, cfg ReaperConfig, logger output.Logger) *Reaper {
	if logger == nil {
		logger = output.Discard
	}
	return &Reaper{
		provider: provider,
		jobs:     jobs,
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
	"naokifile_evaluation",
	"smoke",
}

type listedEnv struct {
	phase string
	env   output.ListedEnvironment
}

func (r *Reaper) sweepOnce(ctx context.Context) error {
	now := r.now()
	var listed []listedEnv
	for _, phase := range reaperPhases {
		envs, err := r.provider.List(ctx, map[string]string{"naoki.phase": phase})
		if err != nil {
			return err
		}
		for _, c := range envs {
			listed = append(listed, listedEnv{phase: phase, env: c})
		}
	}

	jobIDs := make([]string, 0)
	seen := map[string]struct{}{}
	for _, item := range listed {
		id := strings.TrimSpace(item.env.Labels["naoki.job_id"])
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		jobIDs = append(jobIDs, id)
	}

	jobsByID, lookupOK := r.loadJobs(ctx, jobIDs)

	for _, item := range listed {
		c := item.env
		jobID := c.Labels["naoki.job_id"]
		reap, watch := r.shouldReap(c, now, jobsByID, lookupOK)
		if !reap {
			if watch {
				r.logger.Log(domainlog.NewWarn("environment still alive — watching",
					domainlog.Fields("environment_id", c.ID, "job_id", jobID, "phase", item.phase)))
			}
			continue
		}
		r.logger.Log(domainlog.NewWarn("reaping leaked environment",
			domainlog.Fields("environment_id", c.ID, "job_id", jobID, "phase", item.phase)))
		if err := r.provider.Remove(ctx, c.ID); err != nil && !errors.Is(err, output.ErrEnvironmentNotFound) {
			r.logger.Log(domainlog.NewError("remove failed",
				domainlog.Fields("environment_id", c.ID, "phase", item.phase, "err", err)))
		}
	}
	if err := r.provider.PruneOrphanJobNetworks(ctx); err != nil {
		r.logger.Log(domainlog.NewError("reaper network prune failed", domainlog.Field("err", err)))
	}
	return nil
}

func (r *Reaper) loadJobs(ctx context.Context, jobIDs []string) (map[string]*job.Job, bool) {
	if r.jobs == nil || len(jobIDs) == 0 {
		return nil, true
	}
	m, err := r.jobs.GetByIDs(ctx, jobIDs)
	if err != nil {
		r.logger.Log(domainlog.NewError("reaper job lookup failed; skipping reap for labeled containers",
			domainlog.Field("err", err)))
		return nil, false
	}
	return m, true
}

func (r *Reaper) shouldReap(c output.ListedEnvironment, now time.Time, jobs map[string]*job.Job, lookupOK bool) (reap, watch bool) {
	jobID := strings.TrimSpace(c.Labels["naoki.job_id"])
	if jobID == "" {
		return now.Sub(c.CreatedAt) >= r.cfg.ReapAge, false
	}
	if !lookupOK {
		return false, true
	}

	j := jobs[jobID]
	if j == nil {
		r.logger.Log(domainlog.NewWarn("reaper: job not found for labeled container; using container age",
			domainlog.Fields("job_id", jobID, "environment_id", c.ID)))
		return now.Sub(c.CreatedAt) >= r.cfg.ReapAge, false
	}

	switch j.Status {
	case job.StatusRunning:
		stale := r.inactivityAge(j, c, now) >= r.cfg.ReapAge
		return stale, !stale
	case job.StatusFinished:
		return true, false
	case job.StatusQueued:
		return false, true
	default:
		return false, true
	}
}

func (r *Reaper) inactivityAge(j *job.Job, c output.ListedEnvironment, now time.Time) time.Duration {
	if j.LastActivityAt != nil {
		return now.Sub(*j.LastActivityAt)
	}
	return now.Sub(c.CreatedAt)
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
