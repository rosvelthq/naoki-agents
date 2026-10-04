package tail

import (
	"context"
	"database/sql"
	"naokiagents/services/conversations"
	"naokiagents/services/conversations/internal/store"
)

type Postgres struct{ db *sql.DB }

func NewPostgres(db *sql.DB) *Postgres { return &Postgres{db: db} }
func (p *Postgres) Window(ctx context.Context, q conversations.Tail) ([]conversations.Message, error) {
	rows, err := p.db.QueryContext(ctx, store.LineageCTE+` SELECT `+store.MessageColumns+` FROM lineage l CROSS JOIN LATERAL (SELECT m.* FROM thr_messages m WHERE m.organization_id=l.organization_id AND m.thread_id=l.id AND m.position IS NOT NULL AND m.position<=l.max_position AND ($4::bigint = 0 OR m.position < $4::bigint) ORDER BY m.position DESC LIMIT $3) m ORDER BY m.position DESC LIMIT $3`, q.OrganizationID, q.ThreadID, q.MaxRows, q.BeforePosition)
	if err != nil {
		return nil, store.Wrap("tail window", err)
	}
	defer rows.Close()
	return scanRows(rows, "tail window rows")
}
func scanRows(rows *sql.Rows, op string) ([]conversations.Message, error) {
	var out []conversations.Message
	for rows.Next() {
		m, err := store.ScanMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, store.Wrap(op, err)
	}
	return out, nil
}
