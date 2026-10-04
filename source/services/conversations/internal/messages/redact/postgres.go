package redact

import (
	"context"
	"database/sql"
	"github.com/lib/pq"
	"naokiagents/services/conversations"
	"naokiagents/services/conversations/internal/store"
)

type Postgres struct{ db *sql.DB }

func NewPostgres(db *sql.DB) *Postgres { return &Postgres{db: db} }
func (p *Postgres) Redact(ctx context.Context, c conversations.Redact) (int, error) {
	types := make([]string, len(c.Types))
	for i := range c.Types {
		types[i] = string(c.Types[i])
	}
	r, err := p.db.ExecContext(ctx, `UPDATE thr_messages SET payload=payload-'llm',redacted_at=now() WHERE organization_id=$1 AND (NULLIF($2,'')::uuid IS NULL OR thread_id=NULLIF($2,'')::uuid) AND type=ANY($3::text[]) AND created_at<$4 AND redacted_at IS NULL`, c.OrganizationID, c.ThreadID, pq.Array(types), c.Before.UTC())
	if err != nil {
		return 0, store.Wrap("redact messages", err)
	}
	n, _ := r.RowsAffected()
	return int(n), nil
}
