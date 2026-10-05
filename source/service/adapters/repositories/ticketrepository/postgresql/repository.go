package postgresql

import (
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
	"naokiagents/services/conversations"
)

var _ output.TicketRepository = (*Repository)(nil)
var _ output.AgenticThreadLeaseRepository = (*Repository)(nil)
var _ output.CommentPinRepository = (*Repository)(nil)

type Repository struct {
	pg            *postgresql.Client
	org           input.CurrentOrganization
	conversations conversations.Conversations
}

func NewRepository(pg *postgresql.Client, org input.CurrentOrganization, service conversations.Conversations) *Repository {
	if org == nil {
		panic("ticketrepository: current organization is required")
	}
	if service == nil {
		panic("ticketrepository: conversations service is required")
	}
	return &Repository{pg: pg, org: org, conversations: service}
}
