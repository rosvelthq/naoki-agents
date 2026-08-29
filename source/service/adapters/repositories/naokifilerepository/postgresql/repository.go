// Package postgresql is the [output.NaokifileRepository] adapter
// backed by the wsp_naokifiles table.
package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/domain/naokifile"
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
		 FROM wsp_naokifiles
		 WHERE repository_id = $1 AND content IS NOT NULL`,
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
		`INSERT INTO wsp_naokifiles (repository_id, content, status, updated_at, superseded_at)
		 VALUES ($1, $2, 'EVALUATING', now(), NULL)
		 ON CONFLICT (repository_id) DO UPDATE SET
		    content       = EXCLUDED.content,
		    status        = CASE
		                      WHEN wsp_naokifiles.status = 'DISABLED' THEN wsp_naokifiles.status
		                      ELSE 'EVALUATING'
		                    END,
		    last_error    = NULL,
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

func (r *Repository) EnsureUnconfigured(ctx context.Context, repoID string) error {
	if repoID == "" {
		return errors.New("repo id is required")
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO wsp_naokifiles (repository_id, content, status, updated_at)
		 VALUES ($1, NULL, 'UNCONFIGURED', now())
		 ON CONFLICT (repository_id) DO UPDATE SET
		    status = CASE
		               WHEN wsp_naokifiles.status IN ('RUNNABLE', 'EVALUATING', 'DISABLED')
		                 THEN wsp_naokifiles.status
		               ELSE 'UNCONFIGURED'
		             END,
		    last_error = CASE
		                   WHEN wsp_naokifiles.status IN ('RUNNABLE', 'EVALUATING', 'DISABLED')
		                     THEN wsp_naokifiles.last_error
		                   ELSE NULL
		                 END,
		    updated_at = now()`,
		repoID,
	)
	if err != nil {
		return fmt.Errorf("ensure unconfigured naokifile workspace: %w", err)
	}
	return nil
}

func (r *Repository) SetWorkspaceStatus(
	ctx context.Context,
	repoID string,
	status naokifile.WorkspaceStatus,
	lastError string,
	markEvaluated bool,
) error {
	if repoID == "" {
		return errors.New("repo id is required")
	}
	if !status.Valid() {
		return fmt.Errorf("invalid workspace status %q", status)
	}
	var errMsg sql.NullString
	if strings.TrimSpace(lastError) != "" {
		errMsg = sql.NullString{String: lastError, Valid: true}
	}
	clearEvaluated := status == naokifile.WorkspaceStatusFailed || status == naokifile.WorkspaceStatusUnconfigured
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO wsp_naokifiles (repository_id, content, status, last_error, evaluated_at, updated_at)
		 VALUES ($1, NULL, $2, $3,
		         CASE WHEN $4 THEN now() ELSE NULL END,
		         now())
		 ON CONFLICT (repository_id) DO UPDATE SET
		    status = EXCLUDED.status,
		    last_error = EXCLUDED.last_error,
		    evaluated_at = CASE
		                     WHEN $4 THEN now()
		                     WHEN $5 THEN NULL
		                     ELSE wsp_naokifiles.evaluated_at
		                   END,
		    updated_at = now()`,
		repoID, string(status), errMsg, markEvaluated, clearEvaluated,
	)
	if err != nil {
		return fmt.Errorf("set naokifile workspace status: %w", err)
	}
	return nil
}

func (r *Repository) GetWorkspace(ctx context.Context, repoID string) (output.NaokifileWorkspace, error) {
	if repoID == "" {
		return output.NaokifileWorkspace{}, errors.New("repo id is required")
	}
	return r.scanWorkspace(r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT repository_id, status, last_error, evaluated_at, updated_at
		 FROM wsp_naokifiles
		 WHERE repository_id = $1`,
		repoID,
	))
}

func (r *Repository) ListWorkspacesByRepoIDs(ctx context.Context, repoIDs []string) (map[string]output.NaokifileWorkspace, error) {
	out := make(map[string]output.NaokifileWorkspace, len(repoIDs))
	if len(repoIDs) == 0 {
		return out, nil
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT repository_id, status, last_error, evaluated_at, updated_at
		 FROM wsp_naokifiles
		 WHERE repository_id = ANY($1::uuid[])`,
		repoIDs,
	)
	if err != nil {
		return nil, fmt.Errorf("list naokifile workspaces: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		ws, err := r.scanWorkspace(rows)
		if err != nil {
			return nil, err
		}
		out[ws.RepoID] = ws
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list naokifile workspaces: rows: %w", err)
	}
	return out, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func (r *Repository) scanWorkspace(row rowScanner) (output.NaokifileWorkspace, error) {
	var (
		repoID      string
		statusRaw   string
		lastError   sql.NullString
		evaluatedAt sql.NullTime
		updatedAt   time.Time
	)
	if err := row.Scan(&repoID, &statusRaw, &lastError, &evaluatedAt, &updatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return output.NaokifileWorkspace{}, output.ErrNaokifileWorkspaceNotFound
		}
		return output.NaokifileWorkspace{}, fmt.Errorf("scan naokifile workspace: %w", err)
	}
	status, err := naokifile.ParseWorkspaceStatus(statusRaw)
	if err != nil {
		return output.NaokifileWorkspace{}, err
	}
	ws := output.NaokifileWorkspace{
		RepoID:    repoID,
		Status:    status,
		UpdatedAt: updatedAt,
	}
	if lastError.Valid {
		ws.LastError = lastError.String
	}
	if evaluatedAt.Valid {
		t := evaluatedAt.Time
		ws.EvaluatedAt = &t
	}
	return ws, nil
}

func (r *Repository) MarkSuperseded(ctx context.Context, repoID string) error {
	if repoID == "" {
		return errors.New("repo id is required")
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE wsp_naokifiles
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
		`DELETE FROM wsp_naokifiles WHERE repository_id = $1`,
		repoID,
	)
	if err != nil {
		return fmt.Errorf("delete virtual naokifile: %w", err)
	}
	return nil
}
