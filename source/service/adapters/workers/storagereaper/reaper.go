// Package storagereaper sweeps orphaned storage objects. It is a periodic,
// idempotent background loop (not a job kind): two passes over the same state
// produce the same result.
//
// Entry 1 (implemented): a stg_objects row older than ReapAge whose metadata can
// be deleted (no pointer FK references it) — its bytes and row are removed.
// Entry 3 (implemented): a row still referenced by an active pointer FK — the
// metadata delete fails with a foreign-key violation and the object is left
// untouched. This uses the pointer FKs (idn_accounts / org_organizations /
// org_agents → stg_objects) as the source of truth instead of a cross-module
// SQL join, which the module rules forbid.
//
// Entry 2 (implemented): storage bytes under a known prefix with no stg_objects
// row — the object is listed from the Storage API and, if older than ReapAge and
// unbacked by metadata, its bytes are removed. This catches leftovers Entry 1
// can never see (failed uploads, partial deletes) because there is no row to
// start from.
package storagereaper

import (
	"context"
	"strings"
	"time"

	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

const (
	DefaultInterval  = time.Hour
	DefaultReapAge   = 24 * time.Hour
	DefaultBatchSize = 200

	// pgForeignKeyViolationSQLState is the Postgres SQLSTATE raised when deleting
	// a stg_objects row that a pointer FK still references — i.e. the object is
	// live and must not be reaped.
	pgForeignKeyViolationSQLState = "23503"
)

// managedBucketPrefixes are the physical bucket-name prefixes this service owns
// (storageobject.PlatformStorageName / OrganizationStorageName). Entry 2 only
// sweeps buckets it created, never third-party buckets in the same project.
var managedBucketPrefixes = []string{"plt_", "org_"}

// knownObjectPrefixes are the virtual folders images live under (D-12):
// avatars/{account}, logo/{org}, agents/{agent}. Entry 2 walks these so an
// unexpected top-level key is left alone (logged) rather than deleted.
var knownObjectPrefixes = []string{"avatars/", "logo/", "agents/", "attachments/", "assets/"}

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

// Reaper removes orphaned storage objects.
type Reaper struct {
	objects output.ObjectRepository
	buckets output.BucketRepository
	store   output.ObjectStore
	cfg     Config
	logger  output.Logger
	now     func() time.Time
	tick    func(context.Context, time.Duration) bool
}

func NewReaper(objects output.ObjectRepository, buckets output.BucketRepository, store output.ObjectStore, cfg Config, logger output.Logger) *Reaper {
	if logger == nil {
		logger = output.Discard
	}
	return &Reaper{
		objects: objects,
		buckets: buckets,
		store:   store,
		cfg:     cfg.withDefaults(),
		logger:  logger,
		now:     time.Now,
		tick:    sleepUntilTick,
	}
}

// Run blocks until ctx is cancelled, sweeping once per Interval.
func (r *Reaper) Run(ctx context.Context) {
	r.logger.Log(domainlog.NewInfo("storage reaper starting",
		domainlog.Fields("interval", r.cfg.Interval, "reap_age", r.cfg.ReapAge)))
	for {
		if !r.tick(ctx, r.cfg.Interval) {
			return
		}
		if reaped, err := r.SweepOnce(ctx); err != nil {
			r.logger.Log(domainlog.NewError("storage reaper sweep failed", domainlog.Field("err", err)))
		} else if reaped > 0 {
			r.logger.Log(domainlog.NewInfo("storage reaper reclaimed objects", domainlog.Field("count", reaped)))
		}
	}
}

// SweepOnce performs a single idempotent pass and returns the number of objects
// reclaimed. Candidates newer than ReapAge are never considered (grace window
// for uploads whose pointer has not been set yet). It runs Entry 1 (orphan
// metadata → delete row + bytes) followed by Entry 2 (orphan bytes → delete
// bytes); the returned count sums both.
func (r *Reaper) SweepOnce(ctx context.Context) (int, error) {
	cutoff := r.now().Add(-r.cfg.ReapAge)
	candidates, err := r.objects.ListCreatedBefore(ctx, cutoff, r.cfg.BatchSize)
	if err != nil {
		return 0, err
	}

	reaped := 0
	for _, obj := range candidates {
		if err := r.objects.Delete(ctx, obj.ID); err != nil {
			if isForeignKeyViolation(err) {
				// Still referenced by an active pointer — leave it alone (Entry 3).
				continue
			}
			r.logger.Log(domainlog.NewError("storage reaper: delete metadata failed",
				domainlog.Fields("object_id", obj.ID, "err", err)))
			continue
		}

		// Metadata removed: reclaim the bytes too (Entry 1). Best-effort — a
		// leftover object is caught by Entry 2.
		bucket, err := r.buckets.GetByID(ctx, obj.BucketID)
		if err != nil {
			r.logger.Log(domainlog.NewError("storage reaper: resolve bucket failed",
				domainlog.Fields("object_id", obj.ID, "bucket_id", obj.BucketID, "err", err)))
			continue
		}
		if err := r.store.Remove(ctx, bucket.StorageName, obj.ObjectKey); err != nil {
			r.logger.Log(domainlog.NewError("storage reaper: remove bytes failed",
				domainlog.Fields("object_id", obj.ID, "err", err)))
			continue
		}
		reaped++
	}

	reaped += r.sweepOrphanBytes(ctx, cutoff)
	return reaped, nil
}

// sweepOrphanBytes implements Entry 2: it lists the managed buckets and, under
// each known prefix, removes any object older than cutoff that has no
// stg_objects row. It is best-effort and never returns an error — a failure on
// one bucket or object is logged and the sweep moves on, so a transient Storage
// hiccup cannot abort the whole pass. Returns the number of byte objects
// reclaimed.
func (r *Reaper) sweepOrphanBytes(ctx context.Context, cutoff time.Time) int {
	buckets, err := r.store.ListBuckets(ctx)
	if err != nil {
		r.logger.Log(domainlog.NewError("storage reaper: list buckets failed", domainlog.Field("err", err)))
		return 0
	}

	reaped := 0
	for _, bucket := range buckets {
		if !isManagedBucket(bucket) {
			continue
		}
		for _, prefix := range knownObjectPrefixes {
			objects, err := r.store.List(ctx, bucket, prefix)
			if err != nil {
				r.logger.Log(domainlog.NewError("storage reaper: list objects failed",
					domainlog.Fields("bucket", bucket, "prefix", prefix, "err", err)))
				continue
			}
			for _, obj := range objects {
				if obj.UpdatedAt.After(cutoff) {
					// Within the grace window — a recent upload whose row may not
					// be visible yet. Leave it for a later sweep.
					continue
				}
				exists, err := r.objects.ExistsByObjectKey(ctx, obj.Key)
				if err != nil {
					r.logger.Log(domainlog.NewError("storage reaper: check object metadata failed",
						domainlog.Fields("bucket", bucket, "object_key", obj.Key, "err", err)))
					continue
				}
				if exists {
					continue
				}
				if err := r.store.Remove(ctx, bucket, obj.Key); err != nil {
					r.logger.Log(domainlog.NewError("storage reaper: remove orphan bytes failed",
						domainlog.Fields("bucket", bucket, "object_key", obj.Key, "err", err)))
					continue
				}
				r.logger.Log(domainlog.NewInfo("storage reaper: reclaimed orphan bytes",
					domainlog.Fields("bucket", bucket, "object_key", obj.Key)))
				reaped++
			}
		}
	}
	return reaped
}

func isManagedBucket(storageName string) bool {
	for _, prefix := range managedBucketPrefixes {
		if strings.HasPrefix(storageName, prefix) {
			return true
		}
	}
	return false
}

func isForeignKeyViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), pgForeignKeyViolationSQLState)
}

// sleepUntilTick waits for d or ctx cancellation, reporting whether to continue.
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
