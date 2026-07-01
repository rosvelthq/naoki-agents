package postgresql

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.TicketMemberRepository = (*Repository)(nil)

type Repository struct {
	pg  *postgresql.Client
	org input.CurrentOrganization
}

func NewRepository(pg *postgresql.Client, org input.CurrentOrganization) *Repository {
	return &Repository{pg: pg, org: org}
}

func (r *Repository) ListByTicketID(ctx context.Context, ticketID string) ([]ticket.TicketMember, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, organization_id, ticket_id, account_id, created_at
		 FROM tkt_ticket_members
		 WHERE organization_id = $1 AND ticket_id = $2
		 ORDER BY created_at ASC`,
		r.org.ID(), ticketID,
	)
	if err != nil {
		return nil, fmt.Errorf("query ticket members: %w", err)
	}
	defer rows.Close()

	var members []ticket.TicketMember
	for rows.Next() {
		var m ticket.TicketMember
		var createdAt time.Time
		if err := rows.Scan(&m.ID, &m.OrganizationID, &m.TicketID, &m.AccountID, &createdAt); err != nil {
			return nil, fmt.Errorf("scan ticket member: %w", err)
		}
		m.CreatedAt = createdAt
		members = append(members, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ticket members: %w", err)
	}
	return members, nil
}

func (r *Repository) ListAccountIDsByTicketID(ctx context.Context, ticketID string) ([]string, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT account_id
		 FROM tkt_ticket_members
		 WHERE organization_id = $1 AND ticket_id = $2
		 ORDER BY created_at ASC`,
		r.org.ID(), ticketID,
	)
	if err != nil {
		return nil, fmt.Errorf("query ticket member ids: %w", err)
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan ticket member id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ticket member ids: %w", err)
	}
	return ids, nil
}

func (r *Repository) Add(ctx context.Context, ticketID, accountID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO tkt_ticket_members (organization_id, ticket_id, account_id)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (organization_id, ticket_id, account_id) DO NOTHING`,
		r.org.ID(), ticketID, accountID,
	)
	if err != nil {
		return fmt.Errorf("add ticket member: %w", err)
	}
	return nil
}

func (r *Repository) Remove(ctx context.Context, ticketID, accountID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM tkt_ticket_members
		 WHERE organization_id = $1 AND ticket_id = $2 AND account_id = $3`,
		r.org.ID(), ticketID, accountID,
	)
	if err != nil {
		return fmt.Errorf("remove ticket member: %w", err)
	}
	return nil
}
