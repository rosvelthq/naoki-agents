package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.TicketAgentRepository = (*Repository)(nil)

type Repository struct {
	pg  *postgresql.Client
	org input.CurrentOrganization
}

func NewRepository(pg *postgresql.Client, org input.CurrentOrganization) *Repository {
	return &Repository{pg: pg, org: org}
}

func (r *Repository) GetByTicketID(ctx context.Context, ticketID string) (*ticket.TicketAgent, error) {
	var id, orgID, tid, agentID string
	var createdAt time.Time
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, organization_id, ticket_id, agent_id, created_at
		 FROM tkt_ticket_agents WHERE organization_id = $1 AND ticket_id = $2`,
		r.org.ID(), ticketID,
	).Scan(&id, &orgID, &tid, &agentID, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query ticket agent: %w", err)
	}
	return &ticket.TicketAgent{
		ID: id, OrganizationID: orgID, TicketID: tid, AgentID: agentID, CreatedAt: createdAt,
	}, nil
}

func (r *Repository) SetAssignment(ctx context.Context, ticketID string, agentID *string) error {
	if agentID == nil || *agentID == "" {
		_, err := r.pg.Conn(ctx).ExecContext(ctx,
			`DELETE FROM tkt_ticket_agents WHERE organization_id = $1 AND ticket_id = $2`, r.org.ID(), ticketID)
		if err != nil {
			return fmt.Errorf("clear ticket agent: %w", err)
		}
		return nil
	}
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO tkt_ticket_agents (organization_id, ticket_id, agent_id)
		 VALUES ($1, $2, $3)
		 ON CONFLICT (organization_id, ticket_id) DO UPDATE SET agent_id = EXCLUDED.agent_id`,
		r.org.ID(), ticketID, *agentID,
	)
	if err != nil {
		return fmt.Errorf("set ticket agent: %w", err)
	}
	return nil
}

func (r *Repository) HasActiveAssignment(ctx context.Context, ticketID string) (bool, error) {
	var ok bool
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT EXISTS (
			SELECT 1 FROM tkt_ticket_agents ta
			JOIN org_agents a ON a.organization_id = ta.organization_id AND a.id = ta.agent_id
			WHERE ta.organization_id = $1 AND ta.ticket_id = $2 AND a.status = 'ACTIVE'
		)`,
		r.org.ID(), ticketID,
	).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("has active assignment: %w", err)
	}
	return ok, nil
}
