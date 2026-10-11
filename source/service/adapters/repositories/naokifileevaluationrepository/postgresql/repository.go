package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.NaokifileEvaluationRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

func (r *Repository) Create(ctx context.Context, evaluation naokifile.Evaluation) (*naokifile.Evaluation, error) {
	if evaluation.OrganizationID == "" || evaluation.ProjectID == "" || evaluation.RepositoryID == "" || evaluation.RevisionID == "" {
		return nil, errors.New("organization_id, project_id, repository_id and revision_id are required")
	}
	if !evaluation.Operation.IsValid() || !evaluation.State.IsValid() || evaluation.IdempotencyKey == "" {
		return nil, errors.New("valid operation, state and idempotency_key are required")
	}
	if evaluation.DocumentHash == "" || evaluation.ImageFingerprint == "" || evaluation.BaseCommitSHA == "" || evaluation.ConfigHash == "" {
		return nil, errors.New("document_hash, image_fingerprint, base_commit_sha and config_hash are required")
	}
	if evaluation.Phase != "" && !evaluation.Phase.IsValid() {
		return nil, errors.New("invalid phase")
	}
	out, err := r.scanRow(r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO wsp_naokifile_evaluations (
		    id, organization_id, project_id, repository_id, revision_id, retry_of_evaluation_id, operation, state, phase,
		    sequence, idempotency_key, document_hash, image_fingerprint, base_commit_sha, config_hash, job_id, image_build_id,
		    environment_id, error_code, error_summary, log_tail, requested_by_account_id, created_at, started_at, finished_at, cancelled_at
		 ) VALUES (
		    COALESCE(NULLIF($1, '')::uuid, uuidv7()), $2, $3, $4, $5::uuid, NULLIF($6, '')::uuid, $7, $8, NULLIF($9, ''),
		    $10, $11::uuid, $12, $13, $14, $15, NULLIF($16, '')::uuid, NULLIF($17, '')::uuid, NULLIF($18, '')::uuid,
		    NULLIF($19, ''), NULLIF($20, ''), NULLIF($21, ''), NULLIF($22, '')::uuid, now(), $23, $24, $25
		 )
		 ON CONFLICT (organization_id, project_id, repository_id, idempotency_key) DO NOTHING
		 RETURNING `+evaluationColumns,
		evaluation.ID, evaluation.OrganizationID, evaluation.ProjectID, evaluation.RepositoryID, evaluation.RevisionID,
		evaluation.RetryOfEvaluationID, evaluation.Operation, evaluation.State, evaluation.Phase, evaluation.Sequence,
		evaluation.IdempotencyKey, evaluation.DocumentHash, evaluation.ImageFingerprint, evaluation.BaseCommitSHA, evaluation.ConfigHash,
		evaluation.JobID, evaluation.ImageBuildID, evaluation.EnvironmentID, evaluation.ErrorCode, evaluation.ErrorSummary, evaluation.LogTail,
		evaluation.RequestedByAccountID, evaluation.StartedAt, evaluation.FinishedAt, evaluation.CancelledAt,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return r.getByIdempotencyKey(ctx, evaluation.OrganizationID, evaluation.ProjectID, evaluation.RepositoryID, evaluation.IdempotencyKey)
	}
	if err != nil {
		return nil, fmt.Errorf("create naokifile evaluation: %w", err)
	}
	return out, nil
}

func (r *Repository) Get(ctx context.Context, organizationID, projectID, repositoryID, evaluationID string) (*naokifile.Evaluation, error) {
	if organizationID == "" || projectID == "" || repositoryID == "" || evaluationID == "" {
		return nil, errors.New("organization_id, project_id, repository_id and evaluation_id are required")
	}
	out, err := r.scanRow(r.pg.Conn(ctx).QueryRowContext(ctx, `SELECT `+evaluationColumns+`
		 FROM wsp_naokifile_evaluations
		 WHERE organization_id = $1 AND project_id = $2 AND repository_id = $3 AND id = $4`,
		organizationID, projectID, repositoryID, evaluationID,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get naokifile evaluation: %w", err)
	}
	return out, nil
}

func (r *Repository) List(ctx context.Context, organizationID, projectID, repositoryID string) ([]naokifile.Evaluation, error) {
	if organizationID == "" || projectID == "" || repositoryID == "" {
		return nil, errors.New("organization_id, project_id and repository_id are required")
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, `SELECT `+evaluationColumns+`
		 FROM wsp_naokifile_evaluations
		 WHERE organization_id = $1 AND project_id = $2 AND repository_id = $3
		 ORDER BY created_at DESC, id DESC`, organizationID, projectID, repositoryID)
	if err != nil {
		return nil, fmt.Errorf("list naokifile evaluations: %w", err)
	}
	defer rows.Close()

	var out []naokifile.Evaluation
	for rows.Next() {
		evaluation, err := scanEvaluation(rows)
		if err != nil {
			return nil, fmt.Errorf("scan naokifile evaluation: %w", err)
		}
		out = append(out, *evaluation)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate naokifile evaluations: %w", err)
	}
	return out, nil
}

func (r *Repository) Transition(ctx context.Context, evaluation naokifile.Evaluation, expectedState naokifile.EvaluationState, expectedSequence int64) (*naokifile.Evaluation, error) {
	if evaluation.ID == "" || evaluation.OrganizationID == "" || evaluation.ProjectID == "" || evaluation.RepositoryID == "" {
		return nil, errors.New("id, organization_id, project_id and repository_id are required")
	}
	if !expectedState.IsValid() || !evaluation.State.IsValid() || (evaluation.Phase != "" && !evaluation.Phase.IsValid()) {
		return nil, errors.New("valid expected state, state and phase are required")
	}
	out, err := r.scanRow(r.pg.Conn(ctx).QueryRowContext(ctx,
		`UPDATE wsp_naokifile_evaluations
		 SET state = $5,
		     phase = NULLIF($6, ''),
		     sequence = sequence + 1,
		     job_id = NULLIF($7, '')::uuid,
		     image_build_id = NULLIF($8, '')::uuid,
		     environment_id = NULLIF($9, '')::uuid,
		     error_code = NULLIF($10, ''),
		     error_summary = NULLIF($11, ''),
		     log_tail = NULLIF($12, ''),
		     started_at = $13,
		     finished_at = $14,
		     cancelled_at = $15
		 WHERE id = $1 AND organization_id = $2 AND project_id = $3 AND repository_id = $4
		   AND state = $16 AND sequence = $17
		 RETURNING `+evaluationColumns,
		evaluation.ID, evaluation.OrganizationID, evaluation.ProjectID, evaluation.RepositoryID, evaluation.State, evaluation.Phase,
		evaluation.JobID, evaluation.ImageBuildID, evaluation.EnvironmentID, evaluation.ErrorCode, evaluation.ErrorSummary, evaluation.LogTail,
		evaluation.StartedAt, evaluation.FinishedAt, evaluation.CancelledAt, expectedState, expectedSequence,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, naokifile.ErrRevisionConflict
	}
	if err != nil {
		return nil, fmt.Errorf("transition naokifile evaluation: %w", err)
	}
	return out, nil
}

func (r *Repository) getByIdempotencyKey(ctx context.Context, organizationID, projectID, repositoryID, idempotencyKey string) (*naokifile.Evaluation, error) {
	out, err := r.scanRow(r.pg.Conn(ctx).QueryRowContext(ctx, `SELECT `+evaluationColumns+`
		 FROM wsp_naokifile_evaluations
		 WHERE organization_id = $1 AND project_id = $2 AND repository_id = $3 AND idempotency_key = $4`,
		organizationID, projectID, repositoryID, idempotencyKey,
	))
	if err != nil {
		return nil, fmt.Errorf("get naokifile evaluation by idempotency key: %w", err)
	}
	return out, nil
}

const evaluationColumns = `id, organization_id, project_id, repository_id, revision_id, retry_of_evaluation_id, operation, state, phase,
sequence, idempotency_key, document_hash, image_fingerprint, base_commit_sha, config_hash, job_id, image_build_id,
environment_id, error_code, error_summary, log_tail, requested_by_account_id, created_at, started_at, finished_at, cancelled_at`

type rowScanner interface {
	Scan(...any) error
}

func (r *Repository) scanRow(row *sql.Row) (*naokifile.Evaluation, error) {
	return scanEvaluation(row)
}

func scanEvaluation(row rowScanner) (*naokifile.Evaluation, error) {
	var (
		out                                                                                                           naokifile.Evaluation
		retryOfEvaluationID, phase, jobID, imageBuildID, environmentID, errorCode, errorSummary, logTail, requestedBy sql.NullString
		startedAt, finishedAt, cancelledAt                                                                            sql.NullTime
		operation, state                                                                                              string
	)
	if err := row.Scan(
		&out.ID, &out.OrganizationID, &out.ProjectID, &out.RepositoryID, &out.RevisionID, &retryOfEvaluationID, &operation,
		&state, &phase, &out.Sequence, &out.IdempotencyKey, &out.DocumentHash, &out.ImageFingerprint, &out.BaseCommitSHA,
		&out.ConfigHash, &jobID, &imageBuildID, &environmentID, &errorCode, &errorSummary, &logTail, &requestedBy,
		&out.CreatedAt, &startedAt, &finishedAt, &cancelledAt,
	); err != nil {
		return nil, err
	}
	out.Operation = naokifile.Operation(operation)
	out.State = naokifile.EvaluationState(state)
	if retryOfEvaluationID.Valid {
		out.RetryOfEvaluationID = retryOfEvaluationID.String
	}
	if phase.Valid {
		out.Phase = naokifile.EvaluationPhase(phase.String)
	}
	if jobID.Valid {
		out.JobID = jobID.String
	}
	if imageBuildID.Valid {
		out.ImageBuildID = imageBuildID.String
	}
	if environmentID.Valid {
		out.EnvironmentID = environmentID.String
	}
	if errorCode.Valid {
		out.ErrorCode = errorCode.String
	}
	if errorSummary.Valid {
		out.ErrorSummary = errorSummary.String
	}
	if logTail.Valid {
		out.LogTail = logTail.String
	}
	if requestedBy.Valid {
		out.RequestedByAccountID = requestedBy.String
	}
	if startedAt.Valid {
		t := startedAt.Time
		out.StartedAt = &t
	}
	if finishedAt.Valid {
		t := finishedAt.Time
		out.FinishedAt = &t
	}
	if cancelledAt.Valid {
		t := cancelledAt.Time
		out.CancelledAt = &t
	}
	return &out, nil
}
