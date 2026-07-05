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

// ExpiredEnvironment is a TTL-elapsed environment row returned by [ListExpiredFn].
type ExpiredEnvironment struct {
	ID             string
	OrganizationID string
}

type ListExpiredFn func(ctx context.Context) ([]ExpiredEnvironment, error)
type DestroyFn func(ctx context.Context, orgID, environmentID string) error

type Reaper struct {
	list    ListExpiredFn
	destroy DestroyFn
	logger  output.Logger
	cfg     Config
}

func New(list ListExpiredFn, destroy DestroyFn, cfg Config, logger output.Logger) *Reaper {
	if cfg.Interval <= 0 {
		cfg.Interval = DefaultInterval
	}
	if logger == nil {
		logger = output.Discard
	}
	return &Reaper{list: list, destroy: destroy, logger: logger, cfg: cfg}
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
	if r.list == nil || r.destroy == nil {
		return nil
	}
	rows, err := r.list(ctx)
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
