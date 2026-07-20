package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) CreateThread(ctx context.Context, t ticket.Thread) (string, error) {
	if t.Type.RequiresTicket() && t.TicketID == "" {
		return "", fmt.Errorf("create thread: ticket_id required for type %s", t.Type)
	}
	if !t.Type.RequiresTicket() && t.TicketID != "" {
		return "", fmt.Errorf("create thread: type %s must not attach a ticket", t.Type)
	}

	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin create thread: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var id string
	err = tx.QueryRowContext(ctx,
		`INSERT INTO thr_threads (organization_id, type, title, name, assigned_agent_id, created_by, created_at, updated_at)
		 VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, now(), now())
		 RETURNING id`,
		r.org.ID(), string(t.Type), nullableString(t.Title), t.Name, t.AssignedAgentID, nullableString(t.CreatedBy),
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("insert thr_threads: %w", err)
	}

	if t.TicketID != "" {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO thr_ticket_threads (organization_id, ticket_id, thread_id)
			 VALUES ($1, $2, $3)`,
			r.org.ID(), t.TicketID, id,
		); err != nil {
			return "", fmt.Errorf("insert thr_ticket_threads: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit create thread: %w", err)
	}
	committed = true
	return id, nil
}

func (r *Repository) GetThreadByID(ctx context.Context, id string) (*ticket.Thread, error) {
	th, err := scanThread(r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT t.id, t.organization_id, l.ticket_id, t.type, t.title, t.name, t.assigned_agent_id, t.created_by,
		        t.created_at, t.updated_at, t.archived_at
		 FROM thr_threads t
		 LEFT JOIN thr_ticket_threads l
		   ON l.organization_id = t.organization_id AND l.thread_id = t.id
		 WHERE t.organization_id = $1 AND t.id = $2`,
		r.org.ID(), id,
	), nil)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get thread: %w", err)
	}
	return &th, nil
}

func (r *Repository) UpdateThread(ctx context.Context, t ticket.Thread) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE thr_threads
		 SET name = NULLIF($3, ''), assigned_agent_id = $4, updated_at = now()
		 WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), t.ID, t.Name, t.AssignedAgentID,
	)
	if err != nil {
		return fmt.Errorf("update thread: %w", err)
	}
	return nil
}

func (r *Repository) AddThreadMember(ctx context.Context, threadID, accountID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO thr_thread_members (organization_id, thread_id, account_id, role)
		 VALUES ($1, $2, $3, 'participant')
		 ON CONFLICT (organization_id, thread_id, account_id) DO NOTHING`,
		r.org.ID(), threadID, accountID,
	)
	if err != nil {
		return fmt.Errorf("add thread member: %w", err)
	}
	return nil
}

func (r *Repository) RemoveThreadMember(ctx context.Context, threadID, accountID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM thr_thread_members
		 WHERE organization_id = $1 AND thread_id = $2 AND account_id = $3`,
		r.org.ID(), threadID, accountID,
	)
	if err != nil {
		return fmt.Errorf("remove thread member: %w", err)
	}
	return nil
}

func (r *Repository) ListThreadMemberAccountIDs(ctx context.Context, threadID string) ([]string, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT account_id FROM thr_thread_members
		 WHERE organization_id = $1 AND thread_id = $2
		 ORDER BY joined_at ASC`,
		r.org.ID(), threadID,
	)
	if err != nil {
		return nil, fmt.Errorf("query thread member ids: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan thread member id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (r *Repository) DeleteThread(ctx context.Context, id string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM thr_threads WHERE organization_id = $1 AND id = $2`,
		r.org.ID(), id,
	)
	if err != nil {
		return fmt.Errorf("delete thread: %w", err)
	}
	return nil
}

func (r *Repository) ListThreads(ctx context.Context, ticketID string, offset, limit int) ([]ticket.Thread, int, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT t.id, t.organization_id, l.ticket_id, t.type, t.title, t.name, t.assigned_agent_id, t.created_by,
		        t.created_at, t.updated_at, t.archived_at,
		        count(*) OVER() AS total
		 FROM thr_threads t
		 INNER JOIN thr_ticket_threads l
		   ON l.organization_id = t.organization_id AND l.thread_id = t.id
		 WHERE t.organization_id = $1 AND l.ticket_id = $2
		 ORDER BY t.created_at DESC, t.id
		 OFFSET $3 LIMIT NULLIF($4, 0)`,
		r.org.ID(), ticketID, offset, limit,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query threads: %w", err)
	}
	defer rows.Close()

	var items []ticket.Thread
	var total int
	for rows.Next() {
		th, err := scanThread(rows, &total)
		if err != nil {
			return nil, 0, fmt.Errorf("scan thread: %w", err)
		}
		items = append(items, th)
	}
	return items, total, rows.Err()
}

func scanThread(row interface {
	Scan(dest ...any) error
}, total *int) (ticket.Thread, error) {
	var th ticket.Thread
	var ticketID sql.NullString
	var title sql.NullString
	var name sql.NullString
	var assignedAgentID sql.NullString
	var createdBy sql.NullString
	var archivedAt sql.NullTime
	var updatedAt sql.NullTime
	dest := []any{
		&th.ID,
		&th.OrganizationID,
		&ticketID,
		&th.Type,
		&title,
		&name,
		&assignedAgentID,
		&createdBy,
		&th.CreatedAt,
		&updatedAt,
		&archivedAt,
	}
	if total != nil {
		dest = append(dest, total)
	}
	if err := row.Scan(dest...); err != nil {
		return ticket.Thread{}, err
	}
	if ticketID.Valid {
		th.TicketID = ticketID.String
	}
	if title.Valid {
		th.Title = &title.String
	}
	th.Name = name.String
	if assignedAgentID.Valid {
		th.AssignedAgentID = &assignedAgentID.String
	}
	if createdBy.Valid {
		th.CreatedBy = &createdBy.String
	}
	if updatedAt.Valid {
		th.UpdatedAt = updatedAt.Time
	}
	if archivedAt.Valid {
		th.ArchivedAt = &archivedAt.Time
	}
	return th, nil
}

func nullableString(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}
