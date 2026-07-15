package overlaystest

import (
	"context"
	"errors"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/variable"
	"naokiagents/service/core/ports/output"
)

type FakeTickets struct {
	GetByIDFn func(ctx context.Context, id string) (*ticket.Ticket, error)
}

func (f *FakeTickets) GetByID(ctx context.Context, id string) (*ticket.Ticket, error) {
	if f.GetByIDFn != nil {
		return f.GetByIDFn(ctx, id)
	}
	return &ticket.Ticket{ID: id, ActiveValueTarget: "development", ActiveRunMode: "run"}, nil
}

// Minimal stubs so tests compile against TicketRepository if needed via casting.
// Overlay UCs only call GetByID + Update on tickets for runtimevars.

type FakeOverlays struct {
	ListFn   func(ctx context.Context, ticketID string) ([]variable.Overlay, error)
	UpsertFn func(ctx context.Context, o variable.Overlay) error
	DeleteFn func(ctx context.Context, ticketID, repositoryID, name string, target variable.ValueTarget) error
}

var _ output.TicketVariableOverlayRepository = (*FakeOverlays)(nil)

func (f *FakeOverlays) ListByTicket(ctx context.Context, ticketID string) ([]variable.Overlay, error) {
	if f.ListFn != nil {
		return f.ListFn(ctx, ticketID)
	}
	return nil, nil
}
func (f *FakeOverlays) Upsert(ctx context.Context, o variable.Overlay) error {
	if f.UpsertFn != nil {
		return f.UpsertFn(ctx, o)
	}
	return nil
}
func (f *FakeOverlays) Delete(ctx context.Context, ticketID, repositoryID, name string, target variable.ValueTarget) error {
	if f.DeleteFn != nil {
		return f.DeleteFn(ctx, ticketID, repositoryID, name, target)
	}
	return nil
}
func (f *FakeOverlays) DeleteByTicket(ctx context.Context, ticketID string) error {
	return nil
}

var ErrNotImpl = errors.New("not implemented")
