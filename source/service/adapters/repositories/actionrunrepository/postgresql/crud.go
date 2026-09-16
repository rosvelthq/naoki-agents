package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/actionrun"
)

const actionRunColumns = `id, organization_id, project_id, ticket_id, action_kind, occurrence_key,
	status, job_id, current_step, error_code, error_message, created_at, updated_at`

func (r *Repository) Create(ctx context.Context, run actionrun.Run) (*actionrun.Run, error) {
	var out actionrun.Run
	var jobID, currentStep, errorCode, errorMessage sql.NullString
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO nk_action_runs (
			organization_id, project_id, ticket_id, action_kind, occurrence_key,
			status, job_id, current_step, error_code, error_message
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		RETURNING `+actionRunColumns,
		r.org.ID(), run.ProjectID, run.TicketID, string(run.ActionKind), run.OccurrenceKey,
		string(run.Status), nullIfEmpty(run.JobID), nullIfEmpty(run.CurrentStep),
		nullIfEmpty(run.ErrorCode), nullIfEmpty(run.ErrorMessage),
	).Scan(
		&out.ID, &out.OrganizationID, &out.ProjectID, &out.TicketID, &out.ActionKind, &out.OccurrenceKey,
		&out.Status, &jobID, &currentStep, &errorCode, &errorMessage, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("insert action run: %w", err)
	}
	out.JobID = jobID.String
	out.CurrentStep = currentStep.String
	out.ErrorCode = errorCode.String
	out.ErrorMessage = errorMessage.String
	return &out, nil
}

func (r *Repository) GetByID(ctx context.Context, id string) (*actionrun.Run, error) {
	return r.scanOne(ctx,
		`SELECT `+actionRunColumns+` FROM nk_action_runs WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), id,
	)
}

func (r *Repository) GetByOccurrence(
	ctx context.Context,
	ticketID string,
	actionKind actionrun.ActionKind,
	occurrenceKey string,
) (*actionrun.Run, error) {
	return r.scanOne(ctx,
		`SELECT `+actionRunColumns+`
		 FROM nk_action_runs
		 WHERE organization_id = $1 AND ticket_id = $2 AND action_kind = $3 AND occurrence_key = $4`,
		r.org.ID(), ticketID, string(actionKind), occurrenceKey,
	)
}

func (r *Repository) Update(ctx context.Context, run actionrun.Run) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE nk_action_runs SET
			status = $3, job_id = $4, current_step = $5,
			error_code = $6, error_message = $7, updated_at = now()
		 WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), run.ID, string(run.Status), nullIfEmpty(run.JobID),
		nullIfEmpty(run.CurrentStep), nullIfEmpty(run.ErrorCode), nullIfEmpty(run.ErrorMessage),
	)
	if err != nil {
		return fmt.Errorf("update action run: %w", err)
	}
	return nil
}

func (r *Repository) ListByProject(ctx context.Context, projectID string, offset, limit int) ([]actionrun.Run, int, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT `+actionRunColumns+`, count(*) OVER() AS total
		 FROM nk_action_runs
		 WHERE organization_id = $1 AND project_id = $2
		 ORDER BY created_at DESC
		 OFFSET $3 LIMIT NULLIF($4, 0)`,
		r.org.ID(), projectID, offset, limit,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query action runs: %w", err)
	}
	defer rows.Close()

	var items []actionrun.Run
	var total int
	for rows.Next() {
		var out actionrun.Run
		var jobID, currentStep, errorCode, errorMessage sql.NullString
		if err := rows.Scan(
			&out.ID, &out.OrganizationID, &out.ProjectID, &out.TicketID, &out.ActionKind, &out.OccurrenceKey,
			&out.Status, &jobID, &currentStep, &errorCode, &errorMessage, &out.CreatedAt, &out.UpdatedAt,
			&total,
		); err != nil {
			return nil, 0, fmt.Errorf("scan action run: %w", err)
		}
		out.JobID = jobID.String
		out.CurrentStep = currentStep.String
		out.ErrorCode = errorCode.String
		out.ErrorMessage = errorMessage.String
		items = append(items, out)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate action runs: %w", err)
	}
	if items == nil {
		items = []actionrun.Run{}
	}
	return items, total, nil
}

func (r *Repository) scanOne(ctx context.Context, q string, args ...any) (*actionrun.Run, error) {
	row := r.pg.Conn(ctx).QueryRowContext(ctx, q, args...)
	var out actionrun.Run
	var jobID, currentStep, errorCode, errorMessage sql.NullString
	err := row.Scan(
		&out.ID, &out.OrganizationID, &out.ProjectID, &out.TicketID, &out.ActionKind, &out.OccurrenceKey,
		&out.Status, &jobID, &currentStep, &errorCode, &errorMessage, &out.CreatedAt, &out.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("scan action run: %w", err)
	}
	out.JobID = jobID.String
	out.CurrentStep = currentStep.String
	out.ErrorCode = errorCode.String
	out.ErrorMessage = errorMessage.String
	return &out, nil
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
