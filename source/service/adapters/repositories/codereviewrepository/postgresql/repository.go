// Package postgresql is the Postgres adapter for the
// [output.CodeReviewRepository] port. The table is append-only.
package postgresql

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/domain/codereview"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.CodeReviewRepository = (*Repository)(nil)

// Repository implements [output.CodeReviewRepository] against Postgres.
type Repository struct {
	pg *postgresql.Client
}

// NewRepository constructs the adapter.
func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

// Create inserts one code_review row and returns its generated UUID.
func (r *Repository) Create(ctx context.Context, rev codereview.Review) (string, error) {
	findingsJSON, err := json.Marshal(rev.Findings)
	if err != nil {
		return "", fmt.Errorf("marshal findings: %w", err)
	}
	const q = `
		INSERT INTO code_reviews
			(ticket_id, attempt_id, job_id, verdict, score, summary, findings)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id`
	var id string
	if err := r.pg.Conn(ctx).QueryRowContext(ctx, q,
		rev.TicketID, rev.AttemptID, rev.JobID,
		string(rev.Verdict), rev.Score, rev.Summary, findingsJSON,
	).Scan(&id); err != nil {
		return "", fmt.Errorf("insert code_review: %w", err)
	}
	return id, nil
}

// GetLatestForAttempt returns the most recent review row for the given
// attempt, or nil when none exists.
func (r *Repository) GetLatestForAttempt(ctx context.Context, attemptID string) (*codereview.Review, error) {
	const q = `
		SELECT id, ticket_id, attempt_id, job_id, verdict, score, summary, findings, created_at
		FROM code_reviews
		WHERE attempt_id = $1
		ORDER BY created_at DESC
		LIMIT 1`
	var rev codereview.Review
	var verdict string
	var findingsJSON []byte
	err := r.pg.Conn(ctx).QueryRowContext(ctx, q, attemptID).Scan(
		&rev.ID, &rev.TicketID, &rev.AttemptID, &rev.JobID,
		&verdict, &rev.Score, &rev.Summary, &findingsJSON, &rev.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get code_review for attempt %s: %w", attemptID, err)
	}
	rev.Verdict = codereview.Verdict(verdict)
	if len(findingsJSON) > 0 {
		if err := json.Unmarshal(findingsJSON, &rev.Findings); err != nil {
			return nil, fmt.Errorf("unmarshal findings: %w", err)
		}
	}
	return &rev, nil
}
