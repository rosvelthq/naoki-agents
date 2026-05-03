// Package jobredriver provides the scheduled auto-retry loop for terminal
// FAILED jobs. It polls the queue on a fixed tick, claims rows whose
// retry_after is due and retry_count < retry_max, then calls the redrive
// use case for each.
//
// One instance per service process is enough — FOR UPDATE SKIP LOCKED in
// the ListRedriveable query prevents double-processing across multiple
// running instances.
package jobredriver

import (
	"context"
	"time"

	domainlog "naokiagents/service/core/domain/log"
	redrivejob "naokiagents/service/core/application/usecases/jobs/redrive"
	"naokiagents/service/core/ports/output"
)

const (
	defaultTick  = 30 * time.Second
	defaultBatch = 20
)

// Config tunes the redriver loop.
type Config struct {
	// Tick is the interval between polls. Zero → 30s.
	Tick time.Duration
	// Batch is the maximum number of jobs reclaimed per tick. Zero → 20.
	Batch int
}

func (c Config) withDefaults() Config {
	if c.Tick <= 0 {
		c.Tick = defaultTick
	}
	if c.Batch <= 0 {
		c.Batch = defaultBatch
	}
	return c
}

// Redriver polls the queue and auto-redrives eligible FAILED rows.
type Redriver struct {
	queue     output.JobQueue
	redriveUC *redrivejob.UseCase
	cfg       Config
	logger    output.Logger
	tick      func(context.Context, time.Duration) bool
}

// New returns a Redriver. A nil logger discards output.
func New(queue output.JobQueue, redriveUC *redrivejob.UseCase, cfg Config, logger output.Logger) *Redriver {
	if logger == nil {
		logger = output.Discard
	}
	return &Redriver{
		queue:     queue,
		redriveUC: redriveUC,
		cfg:       cfg.withDefaults(),
		logger:    logger,
		tick:      sleepUntilTick,
	}
}

// Run blocks until ctx is cancelled, polling [output.JobQueue.ListRedriveable]
// on each tick and redriving eligible rows.
func (r *Redriver) Run(ctx context.Context) {
	r.logger.Log(domainlog.NewInfo("job redriver starting",
		domainlog.Fields("tick", r.cfg.Tick, "batch", r.cfg.Batch)))
	for {
		if !r.tick(ctx, r.cfg.Tick) {
			return
		}
		if err := r.sweep(ctx); err != nil {
			r.logger.Log(domainlog.NewError("redriver sweep error", domainlog.Field("err", err)))
		}
	}
}

func (r *Redriver) sweep(ctx context.Context) error {
	ids, err := r.queue.ListRedriveable(ctx, r.cfg.Batch)
	if err != nil {
		return err
	}
	for _, id := range ids {
		_, err := r.redriveUC.Execute(ctx, redrivejob.Command{
			JobID:               id,
			ResetAttempt:        true,
			Force:               false,
			IncrementRetryCount: true,
		})
		if err != nil {
			r.logger.Log(domainlog.NewWarn("auto-redrive failed",
				domainlog.Fields("job_id", id, "err", err)))
		}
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
