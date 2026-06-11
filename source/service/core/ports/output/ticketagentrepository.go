package output

import (
	"context"

	"naokiagents/service/core/domain/ticket"
)

type TicketAgentRepository interface {
	GetByTicketID(ctx context.Context, ticketID string) (*ticket.TicketAgent, error)
	SetAssignment(ctx context.Context, organizationID, ticketID string, agentID *string) error
	HasActiveAssignment(ctx context.Context, ticketID string) (bool, error)
}
