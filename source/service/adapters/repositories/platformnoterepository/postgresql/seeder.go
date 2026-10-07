package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/memory"
	"naokiagents/service/infrastructure/postgresql"
)

func (r *Repository) WithSeedLock(ctx context.Context, fn func(ctx context.Context) error) (bool, error) {
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin seed tx: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit

	var got bool
	if err := tx.QueryRowContext(ctx, `SELECT pg_try_advisory_xact_lock($1)`, seedLockKey).Scan(&got); err != nil {
		return false, fmt.Errorf("take seed lock: %w", err)
	}
	if !got {
		return false, nil
	}
	if err := fn(postgresql.WithTx(ctx, tx)); err != nil {
		return true, err
	}
	if err := tx.Commit(); err != nil {
		return true, fmt.Errorf("commit seed tx: %w", err)
	}
	return true, nil
}

func (r *Repository) UpsertBySourceKey(ctx context.Context, n memory.PlatformNote) (bool, error) {
	if err := n.Validate(); err != nil {
		return false, err
	}
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO mem_plt_memories (
			source_key, kind, visibility, public_summary, audience, tags,
			title, body, status, content_hash
		 ) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'ACTIVE',$9)
		 ON CONFLICT (source_key) DO UPDATE SET
			kind = EXCLUDED.kind, visibility = EXCLUDED.visibility,
			public_summary = EXCLUDED.public_summary, audience = EXCLUDED.audience,
			tags = EXCLUDED.tags, title = EXCLUDED.title, body = EXCLUDED.body,
			status = 'ACTIVE', archived_at = NULL,
			content_hash = EXCLUDED.content_hash, updated_at = now()
		 WHERE mem_plt_memories.content_hash <> EXCLUDED.content_hash
		    OR mem_plt_memories.status <> 'ACTIVE'`,
		n.SourceKey, string(n.Kind), string(n.Visibility), nullIfEmpty(n.PublicSummary),
		textArray(n.Audience), textArray(n.Tags), n.Title, n.Body, n.ContentHash)
	if err != nil {
		return false, fmt.Errorf("upsert platform note %s: %w", n.SourceKey, err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("rows affected: %w", err)
	}
	return affected > 0, nil
}

func (r *Repository) ArchiveMissing(ctx context.Context, keepKeys []string) (int, error) {
	res, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE mem_plt_memories
		 SET status = 'ARCHIVED', archived_at = now(), updated_at = now()
		 WHERE status = 'ACTIVE' AND NOT (source_key = ANY($1::text[]))`,
		textArray(keepKeys))
	if err != nil {
		return 0, fmt.Errorf("archive missing platform notes: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("rows affected: %w", err)
	}
	return int(n), nil
}
