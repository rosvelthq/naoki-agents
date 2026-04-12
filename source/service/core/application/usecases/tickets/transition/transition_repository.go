package transition

import (
	"context"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

const relationPageSize = 100

// transitionTicketRepo adapts output.TicketRepository to ticket.TransitionRepository.
// The domain service needs all relations; the port exposes paginated ListRelations.
type transitionTicketRepo struct {
	inner output.TicketRepository
}

func newTransitionTicketRepo(inner output.TicketRepository) ticket.TransitionRepository {
	return transitionTicketRepo{inner: inner}
}

func (r transitionTicketRepo) GetByID(ctx context.Context, id string) (*ticket.Ticket, error) {
	return r.inner.GetByID(ctx, id)
}

func (r transitionTicketRepo) Update(ctx context.Context, t ticket.Ticket) error {
	return r.inner.Update(ctx, t)
}

func (r transitionTicketRepo) ListRelations(ctx context.Context, ticketID string) ([]ticket.Relation, error) {
	var all []ticket.Relation
	offset := 0
	for {
		batch, total, err := r.inner.ListRelations(ctx, ticketID, offset, relationPageSize)
		if err != nil {
			return nil, err
		}
		all = append(all, batch...)
		if len(all) >= total || len(batch) == 0 {
			break
		}
		offset += len(batch)
	}
	return all, nil
}

func (r transitionTicketRepo) ListChildren(ctx context.Context, parentID string) ([]ticket.Relation, error) {
	return r.inner.ListChildren(ctx, parentID)
}

func (r transitionTicketRepo) ListBlockers(ctx context.Context, ticketID string) ([]ticket.Relation, error) {
	return r.inner.ListBlockers(ctx, ticketID)
}

func (r transitionTicketRepo) ListBlockedBy(ctx context.Context, ticketID string) ([]ticket.Relation, error) {
	return r.inner.ListBlockedBy(ctx, ticketID)
}
