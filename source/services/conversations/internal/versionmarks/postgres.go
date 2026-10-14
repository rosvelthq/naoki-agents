package versionmarks

import (
	"context"
	"database/sql"

	"naokiagents/services/conversations"
	"naokiagents/services/conversations/internal/store"
)

type Queries struct{ db *sql.DB }

func New(db *sql.DB) *Queries { return &Queries{db: db} }

func (q *Queries) List(ctx context.Context, in conversations.ListVersionMarks) ([]conversations.VersionMark, error) {
	rows, err := q.db.QueryContext(ctx, store.HistoryCTE+` SELECT vm.turn_id,vm.name,vm.favorite,vm.updated_at
		FROM thr_version_marks vm
		JOIN history h ON h.organization_id=vm.organization_id AND h.id=vm.turn_id
		WHERE vm.organization_id=$1
		ORDER BY h.position`, in.OrganizationID, in.ThreadID)
	if err != nil {
		return nil, store.Wrap("list version marks", err)
	}
	defer rows.Close()
	var out []conversations.VersionMark
	for rows.Next() {
		var mark conversations.VersionMark
		var name sql.NullString
		if err := rows.Scan(&mark.TurnID, &name, &mark.Favorite, &mark.UpdatedAt); err != nil {
			return nil, store.Wrap("scan version mark", err)
		}
		mark.Name = store.StringPtr(name)
		out = append(out, mark)
	}
	if err := rows.Err(); err != nil {
		return nil, store.Wrap("list version mark rows", err)
	}
	return out, nil
}

func (q *Queries) Set(ctx context.Context, in conversations.SetVersionMark) (*conversations.VersionMark, error) {
	if in.Name == nil && !in.Favorite {
		if _, err := q.db.ExecContext(ctx, `DELETE FROM thr_version_marks WHERE organization_id=$1 AND turn_id=$2`, in.OrganizationID, in.TurnID); err != nil {
			return nil, store.Wrap("delete version mark", err)
		}
		return nil, nil
	}
	var mark conversations.VersionMark
	var name sql.NullString
	err := q.db.QueryRowContext(ctx, `INSERT INTO thr_version_marks (organization_id,turn_id,ticket_id,name,favorite,updated_by)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (organization_id,turn_id) DO UPDATE SET
			ticket_id=EXCLUDED.ticket_id,name=EXCLUDED.name,favorite=EXCLUDED.favorite,
			updated_by=EXCLUDED.updated_by,updated_at=now()
		RETURNING turn_id,name,favorite,updated_at`, in.OrganizationID, in.TurnID, in.TicketID, store.Nullable(in.Name), in.Favorite, in.UpdatedBy).Scan(&mark.TurnID, &name, &mark.Favorite, &mark.UpdatedAt)
	if err != nil {
		return nil, store.MapNoRows("set version mark", err)
	}
	mark.Name = store.StringPtr(name)
	return &mark, nil
}
