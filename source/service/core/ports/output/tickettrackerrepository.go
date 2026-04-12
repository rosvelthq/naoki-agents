package output

import (
	"context"

	"naokiagents/service/core/domain/tickettracker"
)

type TicketTrackerRepository interface {
	Create(ctx context.Context, t tickettracker.TicketTracker) (string, error)
	GetByID(ctx context.Context, id string) (*tickettracker.TicketTracker, error)
	ListByOrganization(ctx context.Context, organizationID string, offset, limit int) ([]tickettracker.TicketTracker, int, error)
	Delete(ctx context.Context, id string) error
}
