// Package postgresql is the [output.NaokifileAttemptRepository]
// adapter backed by the naokifile_evaluation_attempts table.
package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/naokifileattempt"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.NaokifileAttemptRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

func (r *Repository) Insert(ctx context.Context, a naokifileattempt.Attempt) error {
	if a.RepositoryID == "" {
		return errors.New("repository_id is required")
	}
	if a.Attempt < 1 {
		return errors.New("attempt must be >= 1")
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO naokifile_evaluation_attempts
		    (repository_id, job_id, attempt, fingerprint, feedback_kind, feedback_msg, workflow, log_tail)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		a.RepositoryID,
		nullString(a.JobID),
		a.Attempt,
		nullString(a.Fingerprint),
		nullString(string(a.FeedbackKind)),
		nullString(a.FeedbackMsg),
		nullString(a.Workflow),
		nullString(a.LogTail),
	)
	if err != nil {
		return fmt.Errorf("insert naokifile_evaluation_attempts: %w", err)
	}
	return nil
}

func nullString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}
