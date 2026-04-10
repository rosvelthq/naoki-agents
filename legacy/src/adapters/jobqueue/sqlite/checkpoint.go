package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/core/domain/job"
)

const upsertCheckpointSQL = `
	INSERT INTO checkpoints (job_id, phase, plan_snapshot, progress_summary, key_decisions, last_errors, tool_outputs, created_at)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT (job_id, phase) DO UPDATE SET
		plan_snapshot = excluded.plan_snapshot,
		progress_summary = excluded.progress_summary,
		key_decisions = excluded.key_decisions,
		last_errors = excluded.last_errors,
		tool_outputs = excluded.tool_outputs,
		created_at = excluded.created_at`

// SaveCheckpoint upserts a checkpoint for a job at a specific phase.
func (r *Repository) SaveCheckpoint(ctx context.Context, jobID string, cp job.Checkpoint) error {
	row, err := fromCheckpoint(cp, jobID)
	if err != nil {
		return fmt.Errorf("save checkpoint: %w", err)
	}
	_, err = r.db.ExecContext(ctx, upsertCheckpointSQL,
		row.JobID, row.Phase, row.PlanSnapshot, row.ProgressSummary,
		row.KeyDecisions, row.LastErrors, row.ToolOutputs, row.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("save checkpoint: %w", err)
	}
	return nil
}

// saveCheckpointTx upserts a checkpoint within an existing transaction.
func saveCheckpointTx(ctx context.Context, tx *sql.Tx, jobID string, cp job.Checkpoint) error {
	row, err := fromCheckpoint(cp, jobID)
	if err != nil {
		return fmt.Errorf("save checkpoint: %w", err)
	}
	_, err = tx.ExecContext(ctx, upsertCheckpointSQL,
		row.JobID, row.Phase, row.PlanSnapshot, row.ProgressSummary,
		row.KeyDecisions, row.LastErrors, row.ToolOutputs, row.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("save checkpoint: %w", err)
	}
	return nil
}

// LoadCheckpoint loads a checkpoint for a job at a specific phase.
func (r *Repository) LoadCheckpoint(ctx context.Context, jobID string, phase job.Phase) (*job.Checkpoint, error) {
	var row checkpointRow
	err := r.db.QueryRowContext(ctx, `
		SELECT job_id, phase, plan_snapshot, progress_summary, key_decisions, last_errors, tool_outputs, created_at
		FROM checkpoints WHERE job_id = ? AND phase = ?`, jobID, string(phase),
	).Scan(
		&row.JobID, &row.Phase, &row.PlanSnapshot, &row.ProgressSummary,
		&row.KeyDecisions, &row.LastErrors, &row.ToolOutputs, &row.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load checkpoint: %w", err)
	}
	cp, err := toCheckpoint(row)
	if err != nil {
		return nil, fmt.Errorf("load checkpoint: %w", err)
	}
	return &cp, nil
}

// LoadLatestCheckpoint loads the most recent checkpoint for a job.
func (r *Repository) LoadLatestCheckpoint(ctx context.Context, jobID string) (*job.Checkpoint, error) {
	var row checkpointRow
	err := r.db.QueryRowContext(ctx, `
		SELECT job_id, phase, plan_snapshot, progress_summary, key_decisions, last_errors, tool_outputs, created_at
		FROM checkpoints WHERE job_id = ? ORDER BY created_at DESC LIMIT 1`, jobID,
	).Scan(
		&row.JobID, &row.Phase, &row.PlanSnapshot, &row.ProgressSummary,
		&row.KeyDecisions, &row.LastErrors, &row.ToolOutputs, &row.CreatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load latest checkpoint: %w", err)
	}
	cp, err := toCheckpoint(row)
	if err != nil {
		return nil, fmt.Errorf("load latest checkpoint: %w", err)
	}
	return &cp, nil
}
