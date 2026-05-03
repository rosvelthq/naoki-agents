// Package postgresql is the [output.NaokifileRepository] adapter
// backed by the virtual_naokifiles table.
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

var _ output.NaokifileRepository = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

func (r *Repository) GetByRepoID(ctx context.Context, repoID string) (output.VirtualNaokifile, error) {
	if repoID == "" {
		return output.VirtualNaokifile{}, errors.New("repo id is required")
	}
	var (
		content      []byte
		updatedAt    time.Time
		supersededAt sql.NullTime
	)
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT content, updated_at, superseded_at
		 FROM virtual_naokifiles
		 WHERE repository_id = $1`,
		repoID,
	).Scan(&content, &updatedAt, &supersededAt)
	if errors.Is(err, sql.ErrNoRows) {
		return output.VirtualNaokifile{}, output.ErrNaokifileNotFound
	}
	if err != nil {
		return output.VirtualNaokifile{}, fmt.Errorf("get virtual naokifile: %w", err)
	}
	out := output.VirtualNaokifile{RepoID: repoID, Content: content, UpdatedAt: updatedAt}
	if supersededAt.Valid {
		t := supersededAt.Time
		out.SupersededAt = &t
	}
	return out, nil
}

func (r *Repository) Upsert(ctx context.Context, repoID string, content []byte) (output.VirtualNaokifile, error) {
	if repoID == "" {
		return output.VirtualNaokifile{}, errors.New("repo id is required")
	}
	if len(content) == 0 {
		return output.VirtualNaokifile{}, errors.New("content is required")
	}
	var (
		updatedAt    time.Time
		supersededAt sql.NullTime
	)
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`INSERT INTO virtual_naokifiles (repository_id, content, updated_at, superseded_at)
		 VALUES ($1, $2, now(), NULL)
		 ON CONFLICT (repository_id) DO UPDATE SET
		    content       = EXCLUDED.content,
		    updated_at    = now(),
		    superseded_at = NULL
		 RETURNING updated_at, superseded_at`,
		repoID, content,
	).Scan(&updatedAt, &supersededAt)
	if err != nil {
		return output.VirtualNaokifile{}, fmt.Errorf("upsert virtual naokifile: %w", err)
	}
	out := output.VirtualNaokifile{RepoID: repoID, Content: content, UpdatedAt: updatedAt}
	if supersededAt.Valid {
		t := supersededAt.Time
		out.SupersededAt = &t
	}
	return out, nil
}

func (r *Repository) MarkSuperseded(ctx context.Context, repoID string) error {
	if repoID == "" {
		return errors.New("repo id is required")
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE virtual_naokifiles
		 SET superseded_at = COALESCE(superseded_at, now())
		 WHERE repository_id = $1`,
		repoID,
	)
	if err != nil {
		return fmt.Errorf("mark superseded: %w", err)
	}
	return nil
}

func (r *Repository) Delete(ctx context.Context, repoID string) error {
	if repoID == "" {
		return errors.New("repo id is required")
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM virtual_naokifiles WHERE repository_id = $1`,
		repoID,
	)
	if err != nil {
		return fmt.Errorf("delete virtual naokifile: %w", err)
	}
	return nil
}
