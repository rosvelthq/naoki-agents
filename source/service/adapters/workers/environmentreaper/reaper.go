package environmentreaper

import (
	"context"
	"time"

	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

const DefaultInterval = 60 * time.Second

type Config struct {
	Interval time.Duration
}

// EnvironmentCandidate identifies an application environment row the reaper may act on.
type EnvironmentCandidate struct {
	ID             string
	OrganizationID string
}

type ListEnvironmentsFn func(ctx context.Context) ([]EnvironmentCandidate, error)
type DestroyFn func(ctx context.Context, orgID, environmentID string) error
type ExistsFn func(ctx context.Context, environmentID string) (bool, error)
type MarkGoneFn func(ctx context.Context, orgID, environmentID string) error

// SweepFn runs extra per-tick work (preview limits); nil skips it.
type SweepFn func(ctx context.Context) error

type Reaper struct {
	listExpired ListEnvironmentsFn
	destroy     DestroyFn
	listRunning ListEnvironmentsFn
	exists      ExistsFn
	markGone    MarkGoneFn
	sweep       SweepFn
	logger      output.Logger
	cfg         Config
}

func New(
	listExpired ListEnvironmentsFn,
	destroy DestroyFn,
	listRunning ListEnvironmentsFn,
	exists ExistsFn,
	markGone MarkGoneFn,
	cfg Config,
	logger output.Logger,
	sweep SweepFn,
) *Reaper {
	if cfg.Interval <= 0 {
		cfg.Interval = DefaultInterval
	}
	if logger == nil {
		logger = output.Discard
	}
	r := &Reaper{
		listExpired: listExpired,
		destroy:     destroy,
		listRunning: listRunning,
		exists:      exists,
		markGone:    markGone,
		logger:      logger,
		cfg:         cfg,
	}
	r.sweep = sweep
	return r
}

func (r *Reaper) Run(ctx context.Context) {
	ticker := time.NewTicker(r.cfg.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := r.sweepOnce(ctx); err != nil {
				r.logger.Log(domainlog.NewError("environment reaper sweep failed", domainlog.Field("err", err)))
			}
		}
	}
}

func (r *Reaper) sweepOnce(ctx context.Context) error {
	if err := r.destroyExpired(ctx); err != nil {
		return err
	}
	if err := r.reconcileGone(ctx); err != nil {
		return err
	}
	if r.sweep != nil {
		return r.sweep(ctx)
	}
	return nil
}

func (r *Reaper) destroyExpired(ctx context.Context) error {
	if r.listExpired == nil || r.destroy == nil {
		return nil
	}
	rows, err := r.listExpired(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := r.destroy(ctx, row.OrganizationID, row.ID); err != nil {
			r.logger.Log(domainlog.NewWarn("environment ttl destroy failed",
				domainlog.Fields("environment_id", row.ID, "err", err)))
		}
	}
	return nil
}

// reconcileGone repairs application rows left RUNNING after the provider has already
// removed their infrastructure. Exists consults the provider control plane only; it
// never health-checks /, /api, or any other route in the user's workload.
func (r *Reaper) reconcileGone(ctx context.Context) error {
	if r.listRunning == nil || r.exists == nil || r.markGone == nil {
		return nil
	}
	rows, err := r.listRunning(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		exists, err := r.exists(ctx, row.ID)
		if err != nil {
			r.logger.Log(domainlog.NewWarn("environment existence check failed",
				domainlog.Fields("environment_id", row.ID, "err", err)))
			continue
		}
		if exists {
			continue
		}
		if err := r.markGone(ctx, row.OrganizationID, row.ID); err != nil {
			r.logger.Log(domainlog.NewWarn("environment gone reconciliation failed",
				domainlog.Fields("environment_id", row.ID, "err", err)))
		}
	}
	return nil
}
