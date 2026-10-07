// Package postgresql implements global memory maintenance. It is intentionally
// separate from organization-scoped note repositories.
package postgresql

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.MemoryMaintenance = (*Repository)(nil)

type Repository struct{ pg *postgresql.Client }

func NewRepository(pg *postgresql.Client) *Repository { return &Repository{pg: pg} }

func (r *Repository) ArchiveUnused(ctx context.Context, cutoff time.Time, limit int) (int, error) {
	return r.archive(ctx, `WITH picked AS (
		SELECT id FROM mem_org_memories
		 WHERE status = 'ACTIVE' AND kind IN ('LESSON','FACT') AND origin <> 'REPO_DOC'
		   AND coalesce(last_used_at, created_at) < $1
		 ORDER BY coalesce(last_used_at, created_at) LIMIT $2
	) UPDATE mem_org_memories n SET status='ARCHIVED', archived_at=now(), updated_at=now()
	  FROM picked WHERE n.id=picked.id`, cutoff, limit)
}

func (r *Repository) ArchiveHarmful(ctx context.Context, limit int) (int, error) {
	return r.archive(ctx, `WITH picked AS (
		SELECT id FROM mem_org_memories WHERE status='ACTIVE' AND harmful >= 3 AND harmful > helpful
		ORDER BY updated_at LIMIT $1
	) UPDATE mem_org_memories n SET status='ARCHIVED', archived_at=now(), updated_at=now()
	  FROM picked WHERE n.id=picked.id`, limit)
}

func (r *Repository) ArchiveUnlinked(ctx context.Context, limit int) (int, error) {
	return r.archive(ctx, `WITH picked AS (
		SELECT n.id FROM mem_org_memories n
		 WHERE n.status='ACTIVE' AND n.repository_id IS NOT NULL
		   AND NOT EXISTS (SELECT 1 FROM vcs_links l WHERE l.organization_id=n.organization_id AND l.repository_id=n.repository_id)
		 ORDER BY n.updated_at LIMIT $1
	) UPDATE mem_org_memories n SET status='ARCHIVED', archived_at=now(), updated_at=now()
	  FROM picked WHERE n.id=picked.id`, limit)
}

func (r *Repository) DeleteArchived(ctx context.Context, cutoff time.Time, limit int) (int, error) {
	var n int
	err := r.pg.Conn(ctx).QueryRowContext(ctx, `WITH picked AS (
		SELECT kind, id FROM (
			SELECT 'org' AS kind, id FROM mem_org_memories WHERE status='ARCHIVED' AND archived_at < $1
			UNION ALL SELECT 'org', id FROM mem_org_memories WHERE status='REJECTED' AND updated_at < $1
			UNION ALL SELECT 'platform', id FROM mem_plt_memories WHERE status='ARCHIVED' AND archived_at < $1
		) candidates LIMIT $2
	), deleted_org AS (DELETE FROM mem_org_memories n USING picked p WHERE p.kind='org' AND n.id=p.id RETURNING n.id),
	deleted_platform AS (DELETE FROM mem_plt_memories n USING picked p WHERE p.kind='platform' AND n.id=p.id RETURNING n.id)
	SELECT (SELECT count(*) FROM deleted_org) + (SELECT count(*) FROM deleted_platform)`, cutoff, limit).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("delete old memory: %w", err)
	}
	return n, nil
}

func (r *Repository) archive(ctx context.Context, query string, args ...any) (int, error) {
	res, err := r.pg.Conn(ctx).ExecContext(ctx, query, args...)
	if err != nil {
		return 0, fmt.Errorf("archive memory: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("memory rows affected: %w", err)
	}
	return int(n), nil
}
