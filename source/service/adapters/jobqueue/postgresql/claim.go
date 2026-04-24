package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

// pgUniqueViolationSQLState is the Postgres SQLSTATE for unique_violation.
// We match on the driver error string instead of depending on the pgconn
// package here — keeps this module's dependency surface unchanged and
// the check is stable across pgx versions.
const pgUniqueViolationSQLState = "23505"

// Claim atomically promotes the oldest highest-priority QUEUED row whose
// kind matches one of `kinds` to RUNNING and returns it. Empty `kinds`
// means "any kind" so the original any-worker behaviour is preserved.
// FOR UPDATE SKIP LOCKED lets multiple workers poll concurrently — each
// grabs a distinct row without serialising on the queue head.
//
// Note: the existing schema still has `locked_by` / `locked_at` columns
// from the legacy jobs design. We populate them because they cost
// nothing and make "which worker holds this?" trivially inspectable.
func (r *Repository) Claim(ctx context.Context, workerID string, kinds []job.Kind) (job.Job, error) {
	args := []any{workerID}
	kindFilter := ""
	if len(kinds) > 0 {
		ks := make([]string, len(kinds))
		for i, k := range kinds {
			ks[i] = string(k)
		}
		args = append(args, ks)
		kindFilter = " AND kind = ANY($2::text[])"
	}

	// Lock-key mutual exclusion: a row whose lock_key is already held by
	// a RUNNING sibling must not be claimed. NULL lock_keys are unaffected
	// (the NOT EXISTS subquery only matches non-null collisions), so any
	// kind that does not opt in pays nothing for this check.
	claimSQL := `
		UPDATE jobs
		SET status     = 'RUNNING',
		    started_at = COALESCE(started_at, now()),
		    locked_by  = $1,
		    locked_at  = now(),
		    updated_at = now()
		WHERE id = (
			SELECT id FROM jobs AS q
			WHERE status = 'QUEUED'` + kindFilter + `
			  AND (q.lock_key IS NULL OR NOT EXISTS (
			      SELECT 1 FROM jobs AS r
			      WHERE r.status   = 'RUNNING'
			        AND r.lock_key = q.lock_key
			  ))
			ORDER BY priority DESC, created_at ASC
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		RETURNING ` + jobColumns

	row := r.pg.Conn(ctx).QueryRowContext(ctx, claimSQL, args...)
	got, err := scanJob(row)
	if err == nil {
		return got, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return job.Job{}, output.ErrNoJob
	}
	// A unique_violation on idx_jobs_running_lock_key means another worker
	// won the race to promote a sibling with the same lock_key between the
	// NOT EXISTS subquery and the UPDATE. Treat it as "nothing claimable
	// right now" so the pool just backs off and re-polls.
	if strings.Contains(err.Error(), pgUniqueViolationSQLState) {
		return job.Job{}, output.ErrNoJob
	}
	return job.Job{}, fmt.Errorf("claim job: %w", err)
}
