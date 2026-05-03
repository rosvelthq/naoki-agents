// Package postgresql is the [output.RepoImageBuildRepository] adapter
// backed by the repo_image_builds table.
package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.RepoImageBuildRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

func (r *Repository) Upsert(ctx context.Context, b repoimagebuild.Build) (*repoimagebuild.Build, error) {
	if b.RepositoryID == "" || b.Fingerprint == "" {
		return nil, errors.New("repository_id and fingerprint are required")
	}
	if b.Status == "" {
		b.Status = repoimagebuild.StatusPending
	}
	if !b.Status.IsValid() {
		return nil, fmt.Errorf("invalid status %q", b.Status)
	}
	switch b.Origin {
	case naokifile.OriginRepoBlob, naokifile.OriginDatabase:
	default:
		return nil, fmt.Errorf("invalid origin %q", b.Origin)
	}

	var digest sql.NullString
	if b.Digest != "" {
		digest = sql.NullString{String: b.Digest, Valid: true}
	}
	var errMsg sql.NullString
	if b.Error != "" {
		errMsg = sql.NullString{String: b.Error, Valid: true}
	}

	out, err := r.scanRow(r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO repo_image_builds
		    (repository_id, fingerprint, digest, origin, status, error, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, $5, $6, now(), now())
		 ON CONFLICT (repository_id, fingerprint) DO UPDATE SET
		    digest     = COALESCE(EXCLUDED.digest, repo_image_builds.digest),
		    origin     = EXCLUDED.origin,
		    status     = EXCLUDED.status,
		    error      = EXCLUDED.error,
		    updated_at = now()
		 RETURNING id, repository_id, fingerprint, digest, origin, status, error, created_at, updated_at,
		            smoke_status, smoke_failed_in, smoke_exit_code, smoke_log_tail, smoke_duration_ms, smoked_at, smoke_skip_reason`,
		b.RepositoryID, b.Fingerprint, digest, string(b.Origin), string(b.Status), errMsg,
	))
	if err != nil {
		return nil, fmt.Errorf("upsert repo_image_builds: %w", err)
	}
	return out, nil
}

func (r *Repository) MarkSucceeded(ctx context.Context, id, digest string) error {
	if id == "" || digest == "" {
		return errors.New("id and digest are required")
	}
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE repo_image_builds
		 SET status = 'succeeded', digest = $2, error = NULL, updated_at = now()
		 WHERE id = $1`,
		id, digest,
	)
	if err != nil {
		return fmt.Errorf("mark succeeded: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("mark succeeded rows: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("repo_image_builds row %s not found", id)
	}
	return nil
}

func (r *Repository) MarkFailed(ctx context.Context, id, errMsg string) error {
	if id == "" || errMsg == "" {
		return errors.New("id and error are required")
	}
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE repo_image_builds
		 SET status = 'failed', error = $2, updated_at = now()
		 WHERE id = $1`,
		id, errMsg,
	)
	if err != nil {
		return fmt.Errorf("mark failed: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("mark failed rows: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("repo_image_builds row %s not found", id)
	}
	return nil
}

func (r *Repository) GetLatest(ctx context.Context, repositoryID string) (*repoimagebuild.Build, error) {
	if repositoryID == "" {
		return nil, errors.New("repository_id is required")
	}
	out, err := r.scanRow(r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, repository_id, fingerprint, digest, origin, status, error, created_at, updated_at,
		        smoke_status, smoke_failed_in, smoke_exit_code, smoke_log_tail, smoke_duration_ms, smoked_at, smoke_skip_reason
		 FROM repo_image_builds
		 WHERE repository_id = $1
		 ORDER BY created_at DESC
		 LIMIT 1`,
		repositoryID,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get latest repo_image_build: %w", err)
	}
	return out, nil
}

func (r *Repository) GetByFingerprint(ctx context.Context, repositoryID, fingerprint string) (*repoimagebuild.Build, error) {
	if repositoryID == "" || fingerprint == "" {
		return nil, errors.New("repository_id and fingerprint are required")
	}
	out, err := r.scanRow(r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, repository_id, fingerprint, digest, origin, status, error, created_at, updated_at,
		        smoke_status, smoke_failed_in, smoke_exit_code, smoke_log_tail, smoke_duration_ms, smoked_at, smoke_skip_reason
		 FROM repo_image_builds
		 WHERE repository_id = $1 AND fingerprint = $2`,
		repositoryID, fingerprint,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get repo_image_build by fingerprint: %w", err)
	}
	return out, nil
}

func (r *Repository) UpdateSmoke(ctx context.Context, id string, s repoimagebuild.SmokeUpdate) error {
	if id == "" {
		return errors.New("id is required")
	}
	if !s.Status.IsValid() {
		return fmt.Errorf("invalid smoke status %q", s.Status)
	}

	var failedIn sql.NullString
	if s.FailedIn != "" {
		failedIn = sql.NullString{String: s.FailedIn, Valid: true}
	}
	var logTail sql.NullString
	if s.LogTail != "" {
		logTail = sql.NullString{String: s.LogTail, Valid: true}
	}
	var smokedAt sql.NullTime
	if !s.SmokedAt.IsZero() {
		smokedAt = sql.NullTime{Time: s.SmokedAt, Valid: true}
	}
	var skipReason sql.NullString
	if s.SkipReason != "" {
		skipReason = sql.NullString{String: s.SkipReason, Valid: true}
	}

	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE repo_image_builds
		 SET smoke_status      = $2,
		     smoke_failed_in   = $3,
		     smoke_exit_code   = $4,
		     smoke_log_tail    = $5,
		     smoke_duration_ms = $6,
		     smoked_at         = $7,
		     smoke_skip_reason = $8,
		     updated_at        = now()
		 WHERE id = $1`,
		id, string(s.Status), failedIn, s.ExitCode, logTail, s.DurationMs, smokedAt, skipReason,
	)
	if err != nil {
		return fmt.Errorf("update smoke: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update smoke rows: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("repo_image_builds row %s not found", id)
	}
	return nil
}

func (r *Repository) scanRow(row *sql.Row) (*repoimagebuild.Build, error) {
	var (
		out             repoimagebuild.Build
		digest          sql.NullString
		errMsg          sql.NullString
		origin          string
		status          string
		smokeStatus     sql.NullString
		smokeFailedIn   sql.NullString
		smokeExit       sql.NullInt64
		smokeLogTail    sql.NullString
		smokeDurationMs sql.NullInt64
		smokedAt        sql.NullTime
		smokeSkipReason sql.NullString
	)
	if err := row.Scan(
		&out.ID, &out.RepositoryID, &out.Fingerprint,
		&digest, &origin, &status, &errMsg,
		&out.CreatedAt, &out.UpdatedAt,
		&smokeStatus, &smokeFailedIn, &smokeExit, &smokeLogTail, &smokeDurationMs, &smokedAt,
		&smokeSkipReason,
	); err != nil {
		return nil, err
	}
	if digest.Valid {
		out.Digest = digest.String
	}
	if errMsg.Valid {
		out.Error = errMsg.String
	}
	out.Origin = naokifile.Origin(origin)
	out.Status = repoimagebuild.Status(status)
	if smokeStatus.Valid {
		out.SmokeStatus = repoimagebuild.SmokeStatus(smokeStatus.String)
	}
	if smokeFailedIn.Valid {
		out.SmokeFailedIn = smokeFailedIn.String
	}
	if smokeExit.Valid {
		out.SmokeExitCode = int(smokeExit.Int64)
	}
	if smokeLogTail.Valid {
		out.SmokeLogTail = smokeLogTail.String
	}
	if smokeDurationMs.Valid {
		out.SmokeDurationMs = int(smokeDurationMs.Int64)
	}
	if smokedAt.Valid {
		t := smokedAt.Time
		out.SmokedAt = &t
	}
	if smokeSkipReason.Valid {
		out.SmokeSkipReason = smokeSkipReason.String
	}
	return &out, nil
}
