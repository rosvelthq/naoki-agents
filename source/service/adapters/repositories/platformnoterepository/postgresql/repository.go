package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"

	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var (
	_ output.PlatformNoteReader = (*Repository)(nil)
	_ output.PlatformNoteSeeder = (*Repository)(nil)
)

// seedLockKey is the advisory lock instances contend on while seeding.
const seedLockKey int64 = 0x6d656d5f706c74

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

const indexColumns = `id, kind, title, tags`

func (r *Repository) ListIndex(ctx context.Context, audience string, tags []string) ([]memory.NoteRef, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT `+indexColumns+` FROM mem_plt_memories
		 WHERE status = 'ACTIVE'
		   AND ($1::text = '' OR $1::text = ANY(audience))
		   AND (cardinality($2::text[]) = 0 OR tags && $2::text[])
		 ORDER BY kind, title`,
		audience, textArray(tags))
	if err != nil {
		return nil, fmt.Errorf("list platform notes: %w", err)
	}
	return scanRefs(rows)
}

func (r *Repository) Search(ctx context.Context, text string, tags []string, limit int) ([]memory.NoteRef, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT `+indexColumns+` FROM mem_plt_memories
		 WHERE status = 'ACTIVE'
		   AND search @@ websearch_to_tsquery('simple', $1)
		   AND (cardinality($2::text[]) = 0 OR tags && $2::text[])
		 ORDER BY ts_rank(search, websearch_to_tsquery('simple', $1)) DESC, title
		 LIMIT $3`,
		text, textArray(tags), limit)
	if err != nil {
		return nil, fmt.Errorf("search platform notes: %w", err)
	}
	return scanRefs(rows)
}

func scanRefs(rows *sql.Rows) ([]memory.NoteRef, error) {
	defer rows.Close()
	var out []memory.NoteRef
	for rows.Next() {
		var ref memory.NoteRef
		var tags pq.StringArray
		if err := rows.Scan(&ref.ID, &ref.Kind, &ref.Title, &tags); err != nil {
			return nil, fmt.Errorf("scan platform note: %w", err)
		}
		ref.Tags = tags
		out = append(out, ref)
	}
	return out, rows.Err()
}

func (r *Repository) Get(ctx context.Context, id string) (*memory.PlatformNote, error) {
	var (
		n                 memory.PlatformNote
		kind, vis, status string
		summary           sql.NullString
		audience, tags    pq.StringArray
	)
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, source_key, kind, visibility, public_summary, audience, tags,
			title, body, status, content_hash, created_at, updated_at
		 FROM mem_plt_memories WHERE id = $1 AND status = 'ACTIVE'`, id,
	).Scan(&n.ID, &n.SourceKey, &kind, &vis, &summary, &audience, &tags,
		&n.Title, &n.Body, &status, &n.ContentHash, &n.CreatedAt, &n.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get platform note: %w", err)
	}
	n.Kind, n.Visibility, n.Status = memory.PlatformKind(kind), memory.Visibility(vis), memory.PlatformStatus(status)
	n.PublicSummary = summary.String
	n.Audience, n.Tags = audience, tags
	return &n, nil
}
