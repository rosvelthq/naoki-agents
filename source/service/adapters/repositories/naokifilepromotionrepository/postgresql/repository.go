package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.NaokifilePromotionRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

func (r *Repository) Create(ctx context.Context, promotion output.NaokifilePromotion) (*output.NaokifilePromotion, error) {
	if err := validatePromotion(promotion); err != nil {
		return nil, err
	}
	out, err := r.scanRow(r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO vcs_naokifile_promotions (
		    id, organization_id, project_id, repository_id, revision_id, document_hash, base_branch, base_commit_sha,
		    head_branch, commit_sha, provider, pull_request_number, pull_request_url, state, requested_by_account_id,
		    error_code, review_ticket_id, created_at, updated_at
		 ) VALUES (
		    COALESCE(NULLIF($1, '')::uuid, uuidv7()), $2, $3, $4, $5::uuid, $6, $7, $8, $9, NULLIF($10, ''),
		    $11, $12, NULLIF($13, ''), $14, $15::uuid, NULLIF($16, ''), NULLIF($17, '')::uuid, now(), now()
		 )
		 RETURNING `+promotionColumns,
		promotion.ID, promotion.OrganizationID, promotion.ProjectID, promotion.RepositoryID, promotion.RevisionID,
		promotion.DocumentHash, promotion.BaseBranch, promotion.BaseCommitSHA, promotion.HeadBranch, promotion.CommitSHA,
		promotion.Provider, nullableInt64(promotion.PullRequestNumber), promotion.PullRequestURL, promotion.State,
		promotion.RequestedByAccountID, promotion.ErrorCode, promotion.ReviewTicketID,
	))
	if err != nil {
		return nil, fmt.Errorf("create naokifile promotion: %w", err)
	}
	return out, nil
}

func (r *Repository) Get(ctx context.Context, organizationID, projectID, repositoryID, revisionID string) (*output.NaokifilePromotion, error) {
	if organizationID == "" || projectID == "" || repositoryID == "" || revisionID == "" {
		return nil, errors.New("organization_id, project_id, repository_id and revision_id are required")
	}
	out, err := r.scanRow(r.pg.Conn(ctx).QueryRowContext(ctx, `SELECT `+promotionColumns+`
		 FROM vcs_naokifile_promotions
		 WHERE organization_id = $1 AND project_id = $2 AND repository_id = $3 AND revision_id = $4`,
		organizationID, projectID, repositoryID, revisionID,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get naokifile promotion: %w", err)
	}
	return out, nil
}

func (r *Repository) Upsert(ctx context.Context, promotion output.NaokifilePromotion) (*output.NaokifilePromotion, error) {
	if err := validatePromotion(promotion); err != nil {
		return nil, err
	}
	out, err := r.scanRow(r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO vcs_naokifile_promotions (
		    id, organization_id, project_id, repository_id, revision_id, document_hash, base_branch, base_commit_sha,
		    head_branch, commit_sha, provider, pull_request_number, pull_request_url, state, requested_by_account_id,
		    error_code, review_ticket_id, created_at, updated_at
		 ) VALUES (
		    COALESCE(NULLIF($1, '')::uuid, uuidv7()), $2, $3, $4, $5::uuid, $6, $7, $8, $9, NULLIF($10, ''),
		    $11, $12, NULLIF($13, ''), $14, $15::uuid, NULLIF($16, ''), NULLIF($17, '')::uuid, now(), now()
		 )
		 ON CONFLICT (organization_id, project_id, repository_id, revision_id) DO UPDATE SET
		    document_hash = EXCLUDED.document_hash,
		    base_branch = EXCLUDED.base_branch,
		    base_commit_sha = EXCLUDED.base_commit_sha,
		    head_branch = EXCLUDED.head_branch,
		    commit_sha = EXCLUDED.commit_sha,
		    provider = EXCLUDED.provider,
		    pull_request_number = EXCLUDED.pull_request_number,
		    pull_request_url = EXCLUDED.pull_request_url,
		    state = EXCLUDED.state,
		    requested_by_account_id = EXCLUDED.requested_by_account_id,
		    error_code = EXCLUDED.error_code,
		    -- Never unlink an existing review ticket: a retried promote sends an
		    -- empty id until it has re-read the row.
		    review_ticket_id = COALESCE(EXCLUDED.review_ticket_id, vcs_naokifile_promotions.review_ticket_id),
		    updated_at = now()
		 RETURNING `+promotionColumns,
		promotion.ID, promotion.OrganizationID, promotion.ProjectID, promotion.RepositoryID, promotion.RevisionID,
		promotion.DocumentHash, promotion.BaseBranch, promotion.BaseCommitSHA, promotion.HeadBranch, promotion.CommitSHA,
		promotion.Provider, nullableInt64(promotion.PullRequestNumber), promotion.PullRequestURL, promotion.State,
		promotion.RequestedByAccountID, promotion.ErrorCode, promotion.ReviewTicketID,
	))
	if err != nil {
		return nil, fmt.Errorf("upsert naokifile promotion: %w", err)
	}
	return out, nil
}

func validatePromotion(promotion output.NaokifilePromotion) error {
	if promotion.OrganizationID == "" || promotion.ProjectID == "" || promotion.RepositoryID == "" || promotion.RevisionID == "" {
		return errors.New("organization_id, project_id, repository_id and revision_id are required")
	}
	if promotion.DocumentHash == "" || promotion.BaseBranch == "" || promotion.BaseCommitSHA == "" || promotion.HeadBranch == "" {
		return errors.New("document_hash, base_branch, base_commit_sha and head_branch are required")
	}
	if promotion.Provider == "" || promotion.State == "" || promotion.RequestedByAccountID == "" {
		return errors.New("provider, state and requested_by_account_id are required")
	}
	return nil
}

func nullableInt64(value *int64) sql.NullInt64 {
	if value == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *value, Valid: true}
}

const promotionColumns = `id, organization_id, project_id, repository_id, revision_id, document_hash, base_branch, base_commit_sha,
head_branch, commit_sha, provider, pull_request_number, pull_request_url, state, requested_by_account_id, error_code,
review_ticket_id, created_at, updated_at`

func (r *Repository) scanRow(row *sql.Row) (*output.NaokifilePromotion, error) {
	var (
		out                                                  output.NaokifilePromotion
		commitSHA, pullRequestURL, errorCode, reviewTicketID sql.NullString
		pullRequestNumber                                    sql.NullInt64
	)
	if err := row.Scan(
		&out.ID, &out.OrganizationID, &out.ProjectID, &out.RepositoryID, &out.RevisionID, &out.DocumentHash,
		&out.BaseBranch, &out.BaseCommitSHA, &out.HeadBranch, &commitSHA, &out.Provider, &pullRequestNumber,
		&pullRequestURL, &out.State, &out.RequestedByAccountID, &errorCode, &reviewTicketID,
		&out.CreatedAt, &out.UpdatedAt,
	); err != nil {
		return nil, err
	}
	if reviewTicketID.Valid {
		out.ReviewTicketID = reviewTicketID.String
	}
	if commitSHA.Valid {
		out.CommitSHA = commitSHA.String
	}
	if pullRequestNumber.Valid {
		value := pullRequestNumber.Int64
		out.PullRequestNumber = &value
	}
	if pullRequestURL.Valid {
		out.PullRequestURL = pullRequestURL.String
	}
	if errorCode.Valid {
		out.ErrorCode = errorCode.String
	}
	return &out, nil
}
