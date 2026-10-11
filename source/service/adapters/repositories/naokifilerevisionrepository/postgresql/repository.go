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

var _ output.NaokifileRevisionRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

func (r *Repository) Create(ctx context.Context, revision naokifile.Revision) (*naokifile.Revision, error) {
	if revision.OrganizationID == "" || revision.ProjectID == "" || revision.RepositoryID == "" {
		return nil, errors.New("organization_id, project_id and repository_id are required")
	}
	if len(revision.AuthoredContent) == 0 || len(revision.NormalizedContent) == 0 {
		return nil, errors.New("authored_content and normalized_content are required")
	}
	if revision.DocumentHash == "" || revision.ImageFingerprint == "" || revision.BaseBranch == "" || revision.BaseCommitSHA == "" {
		return nil, errors.New("document_hash, image_fingerprint, base_branch and base_commit_sha are required")
	}
	if revision.IdempotencyKey == "" || !revision.SourceKind.IsValid() || !revision.AuthorKind.IsValid() || !revision.ProposalState.IsValid() {
		return nil, errors.New("valid source_kind, author_kind, proposal_state and idempotency_key are required")
	}
	out, err := r.scanRow(r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO wsp_naokifile_revisions (
		    id, organization_id, project_id, repository_id, source_kind, authored_content, normalized_content,
		    document_hash, image_fingerprint, parent_revision_id, base_branch, base_commit_sha, author_kind,
		    author_id, idempotency_key, proposal_state, decided_by_account_id, created_at, decided_at
		 ) VALUES (
		    COALESCE(NULLIF($1, '')::uuid, uuidv7()), $2, $3, $4, $5, $6, $7, $8, $9,
		    NULLIF($10, '')::uuid, $11, $12, $13, NULLIF($14, ''), $15::uuid, $16,
		    NULLIF($17, '')::uuid, now(), $18
		 )
		 ON CONFLICT (organization_id, project_id, repository_id, idempotency_key) DO NOTHING
		 RETURNING id, organization_id, project_id, repository_id, source_kind, authored_content, normalized_content,
		           document_hash, image_fingerprint, parent_revision_id, base_branch, base_commit_sha, author_kind,
		           author_id, idempotency_key, proposal_state, decided_by_account_id, created_at, decided_at`,
		revision.ID, revision.OrganizationID, revision.ProjectID, revision.RepositoryID, revision.SourceKind,
		revision.AuthoredContent, revision.NormalizedContent, revision.DocumentHash, revision.ImageFingerprint,
		revision.ParentRevisionID, revision.BaseBranch, revision.BaseCommitSHA, revision.AuthorKind, revision.AuthorID,
		revision.IdempotencyKey, revision.ProposalState, revision.DecidedByAccountID, revision.DecidedAt,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return r.GetByIdempotencyKey(ctx, revision.OrganizationID, revision.ProjectID, revision.RepositoryID, revision.IdempotencyKey)
	}
	if err != nil {
		return nil, fmt.Errorf("create naokifile revision: %w", err)
	}
	return out, nil
}

func (r *Repository) Get(ctx context.Context, organizationID, projectID, repositoryID, revisionID string) (*naokifile.Revision, error) {
	if organizationID == "" || projectID == "" || repositoryID == "" || revisionID == "" {
		return nil, errors.New("organization_id, project_id, repository_id and revision_id are required")
	}
	out, err := r.scanRow(r.pg.Conn(ctx).QueryRowContext(ctx, revisionSelect+`
		 WHERE organization_id = $1 AND project_id = $2 AND repository_id = $3 AND id = $4`,
		organizationID, projectID, repositoryID, revisionID,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get naokifile revision: %w", err)
	}
	return out, nil
}

func (r *Repository) Decide(ctx context.Context, revision naokifile.Revision, expectedState naokifile.ProposalState) (*naokifile.Revision, error) {
	if revision.ID == "" || revision.OrganizationID == "" || revision.ProjectID == "" || revision.RepositoryID == "" {
		return nil, errors.New("id, organization_id, project_id and repository_id are required")
	}
	if !expectedState.IsValid() || !revision.ProposalState.IsValid() || revision.DecidedByAccountID == "" || revision.DecidedAt == nil {
		return nil, errors.New("valid expected and next proposal states, decided_by_account_id and decided_at are required")
	}
	out, err := r.scanRow(r.pg.Conn(ctx).QueryRowContext(ctx,
		`UPDATE wsp_naokifile_revisions
		 SET proposal_state = $5,
		     decided_by_account_id = $6::uuid,
		     decided_at = $7
		 WHERE id = $1 AND organization_id = $2 AND project_id = $3 AND repository_id = $4
		   AND proposal_state = $8
		 RETURNING id, organization_id, project_id, repository_id, source_kind, authored_content, normalized_content,
		           document_hash, image_fingerprint, parent_revision_id, base_branch, base_commit_sha, author_kind,
		           author_id, idempotency_key, proposal_state, decided_by_account_id, created_at, decided_at`,
		revision.ID, revision.OrganizationID, revision.ProjectID, revision.RepositoryID, revision.ProposalState,
		revision.DecidedByAccountID, revision.DecidedAt, expectedState,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, naokifile.ErrRevisionConflict
	}
	if err != nil {
		return nil, fmt.Errorf("decide naokifile proposal: %w", err)
	}
	return out, nil
}

func (r *Repository) GetByIdempotencyKey(ctx context.Context, organizationID, projectID, repositoryID, idempotencyKey string) (*naokifile.Revision, error) {
	out, err := r.scanRow(r.pg.Conn(ctx).QueryRowContext(ctx, revisionSelect+`
		 WHERE organization_id = $1 AND project_id = $2 AND repository_id = $3 AND idempotency_key = $4`,
		organizationID, projectID, repositoryID, idempotencyKey,
	))
	if err != nil {
		return nil, fmt.Errorf("get naokifile revision by idempotency key: %w", err)
	}
	return out, nil
}

const revisionSelect = `SELECT id, organization_id, project_id, repository_id, source_kind, authored_content, normalized_content,
       document_hash, image_fingerprint, parent_revision_id, base_branch, base_commit_sha, author_kind, author_id,
       idempotency_key, proposal_state, decided_by_account_id, created_at, decided_at
FROM wsp_naokifile_revisions`

func (r *Repository) scanRow(row *sql.Row) (*naokifile.Revision, error) {
	var (
		out                              naokifile.Revision
		parentRevisionID, authorID       sql.NullString
		decidedByAccountID               sql.NullString
		decidedAt                        sql.NullTime
		sourceKind, authorKind, proposal string
	)
	if err := row.Scan(
		&out.ID, &out.OrganizationID, &out.ProjectID, &out.RepositoryID, &sourceKind, &out.AuthoredContent,
		&out.NormalizedContent, &out.DocumentHash, &out.ImageFingerprint, &parentRevisionID, &out.BaseBranch,
		&out.BaseCommitSHA, &authorKind, &authorID, &out.IdempotencyKey, &proposal, &decidedByAccountID,
		&out.CreatedAt, &decidedAt,
	); err != nil {
		return nil, err
	}
	out.SourceKind = naokifile.SourceKind(sourceKind)
	out.AuthorKind = naokifile.AuthorKind(authorKind)
	out.ProposalState = naokifile.ProposalState(proposal)
	if parentRevisionID.Valid {
		out.ParentRevisionID = parentRevisionID.String
	}
	if authorID.Valid {
		out.AuthorID = authorID.String
	}
	if decidedByAccountID.Valid {
		out.DecidedByAccountID = decidedByAccountID.String
	}
	if decidedAt.Valid {
		t := decidedAt.Time
		out.DecidedAt = &t
	}
	return &out, nil
}
