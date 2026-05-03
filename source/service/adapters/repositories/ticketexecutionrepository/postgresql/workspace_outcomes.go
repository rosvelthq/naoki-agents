package postgresql

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/service/core/domain/ticketexecution"
)

const outcomeCols = `id, ticket_execution_id, repository_id, branch_name, base_sha, head_sha, pr_number, diff, created_at`

// InsertWorkspaceOutcome appends one row to ticket_execution_workspaces.
// Uniqueness is enforced at the schema level on (ticket_execution_id,
// repository_id).
func (r *Repository) InsertWorkspaceOutcome(ctx context.Context, o ticketexecution.WorkspaceOutcome) (string, error) {
	const q = `
		INSERT INTO ticket_execution_workspaces
			(ticket_execution_id, repository_id, branch_name, base_sha, head_sha, pr_number, diff)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id`

	var id string
	err := r.pg.Conn(ctx).QueryRowContext(ctx, q,
		o.AttemptID, o.RepositoryID, o.BranchName, o.BaseSHA, o.HeadSHA,
		nullInt(o.PRNumber), o.Diff,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert ticket_execution_workspace: %w", err)
	}
	return id, nil
}

// UpdateWorkspaceOutcomePR sets pr_number on the matching outcome row.
func (r *Repository) UpdateWorkspaceOutcomePR(ctx context.Context, outcomeID string, prNumber int) error {
	const q = `UPDATE ticket_execution_workspaces SET pr_number = $2 WHERE id = $1`
	res, err := r.pg.Conn(ctx).ExecContext(ctx, q, outcomeID, prNumber)
	if err != nil {
		return fmt.Errorf("update workspace outcome: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update workspace outcome rows: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("update workspace outcome: id %q not found", outcomeID)
	}
	return nil
}

// ListWorkspaceOutcomes returns every outcome row for the given
// attempt, ordered by created_at.
func (r *Repository) ListWorkspaceOutcomes(ctx context.Context, attemptID string) ([]ticketexecution.WorkspaceOutcome, error) {
	const q = `SELECT ` + outcomeCols + `
		FROM ticket_execution_workspaces
		WHERE ticket_execution_id = $1
		ORDER BY created_at ASC, id ASC`

	rows, err := r.pg.Conn(ctx).QueryContext(ctx, q, attemptID)
	if err != nil {
		return nil, fmt.Errorf("query ticket_execution_workspaces: %w", err)
	}
	defer rows.Close()

	var out []ticketexecution.WorkspaceOutcome
	for rows.Next() {
		var (
			o        ticketexecution.WorkspaceOutcome
			prNumber sql.NullInt64
		)
		if err := rows.Scan(
			&o.ID, &o.AttemptID, &o.RepositoryID, &o.BranchName,
			&o.BaseSHA, &o.HeadSHA, &prNumber, &o.Diff, &o.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan ticket_execution_workspace: %w", err)
		}
		if prNumber.Valid {
			v := int(prNumber.Int64)
			o.PRNumber = &v
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ticket_execution_workspaces: %w", err)
	}
	return out, nil
}
