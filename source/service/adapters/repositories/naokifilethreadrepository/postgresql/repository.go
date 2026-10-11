package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.NaokifileThreadRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

func (r *Repository) CreateThread(ctx context.Context, row output.NaokifileThread) (*output.NaokifileThread, error) {
	if row.OrganizationID == "" || row.ProjectID == "" || row.RepositoryID == "" {
		return nil, errors.New("organization_id, project_id and repository_id are required")
	}
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create naokifile thread: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var threadID string
	var title any
	if row.Title != "" {
		title = row.Title
	}
	var createdBy any
	if row.CreatedBy != "" {
		createdBy = row.CreatedBy
	}
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO thr_threads (organization_id, type, title, created_by, created_at, updated_at)
		 VALUES ($1, 'NAOKIFILE', $2, $3, now(), now())
		 RETURNING id`,
		row.OrganizationID, title, createdBy,
	).Scan(&threadID); err != nil {
		return nil, fmt.Errorf("insert thr_threads: %w", err)
	}
	var createdAt time.Time
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO thr_naokifile_threads (organization_id, project_id, repository_id, thread_id)
		 VALUES ($1, $2, $3, $4)
		 RETURNING created_at`,
		row.OrganizationID, row.ProjectID, row.RepositoryID, threadID,
	).Scan(&createdAt); err != nil {
		return nil, fmt.Errorf("insert thr_naokifile_threads: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit naokifile thread: %w", err)
	}
	row.ThreadID = threadID
	row.CreatedAt = createdAt
	return &row, nil
}

func (r *Repository) Create(ctx context.Context, row output.NaokifileThread) (*output.NaokifileThread, error) {
	if row.OrganizationID == "" || row.ProjectID == "" || row.RepositoryID == "" || row.ThreadID == "" {
		return nil, errors.New("organization_id, project_id, repository_id and thread_id are required")
	}
	var createdAt time.Time
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO thr_naokifile_threads (organization_id, project_id, repository_id, thread_id)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (organization_id, thread_id) DO UPDATE SET thread_id = EXCLUDED.thread_id
		 RETURNING created_at`,
		row.OrganizationID, row.ProjectID, row.RepositoryID, row.ThreadID,
	).Scan(&createdAt)
	if err != nil {
		return nil, fmt.Errorf("create naokifile thread: %w", err)
	}
	row.CreatedAt = createdAt
	return &row, nil
}

func (r *Repository) GetByThread(ctx context.Context, organizationID, threadID string) (*output.NaokifileThread, error) {
	if organizationID == "" || threadID == "" {
		return nil, errors.New("organization_id and thread_id are required")
	}
	var out output.NaokifileThread
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT organization_id, project_id, repository_id, thread_id, created_at
		 FROM thr_naokifile_threads
		 WHERE organization_id = $1 AND thread_id = $2`,
		organizationID, threadID,
	).Scan(&out.OrganizationID, &out.ProjectID, &out.RepositoryID, &out.ThreadID, &out.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get naokifile thread: %w", err)
	}
	return &out, nil
}

func (r *Repository) ListByScope(ctx context.Context, organizationID, projectID, repositoryID string) ([]output.NaokifileThread, error) {
	if organizationID == "" || projectID == "" || repositoryID == "" {
		return nil, errors.New("organization_id, project_id and repository_id are required")
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT organization_id, project_id, repository_id, thread_id, created_at
		 FROM thr_naokifile_threads
		 WHERE organization_id = $1 AND project_id = $2 AND repository_id = $3
		 ORDER BY created_at DESC`,
		organizationID, projectID, repositoryID,
	)
	if err != nil {
		return nil, fmt.Errorf("list naokifile threads: %w", err)
	}
	defer rows.Close()
	var out []output.NaokifileThread
	for rows.Next() {
		var row output.NaokifileThread
		if err := rows.Scan(&row.OrganizationID, &row.ProjectID, &row.RepositoryID, &row.ThreadID, &row.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan naokifile thread: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
