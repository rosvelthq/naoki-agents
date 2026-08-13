package output

import (
	"context"

	"naokiagents/service/core/domain/variable"
)

// VariableRepository persists unified project variables (plain + sensitive)
// keyed by linked repository × value_target.
type VariableRepository interface {
	// ListByRepo returns one row per (name, value_target) for a link.
	// Sensitive rows omit ciphertext/value (Value empty; Reference set).
	ListByRepo(ctx context.Context, projectID, repositoryID string) ([]variable.Variable, error)

	// GetByName returns one variable for the given target, or nil.
	GetByName(ctx context.Context, projectID, repositoryID, name string, target variable.ValueTarget) (*variable.Variable, error)

	// Upsert writes value independently into each listed target row.
	// Callers typically pass a single target (same contract as ticket overlays).
	// When an existing row is Sensitive and !v.Sensitive, returns
	// variable.ErrSensitiveOneWay.
	Upsert(ctx context.Context, v variable.Variable, targets []variable.ValueTarget) error

	// Delete removes the (name, value_target) row. Idempotent.
	Delete(ctx context.Context, projectID, repositoryID, name string, target variable.ValueTarget) error

	// ResolveInjectMap decrypts sensitive values and returns name→value for
	// the given target. Overlay rows for ticketID (if non-empty) win.
	ResolveInjectMap(ctx context.Context, projectID, repositoryID string, target variable.ValueTarget, ticketID string) (map[string]string, error)
}

// VariablePlanRepository is implemented by stores that can preserve integration
// template metadata through runtime resolution. It is separate so adapters that
// only support legacy literal variables remain valid.
type VariablePlanRepository interface {
	ResolveVariablePlan(ctx context.Context, projectID, repositoryID string, target variable.ValueTarget, ticketID string) (variable.ResolutionPlan, error)
}

// TicketVariableOverlayRepository persists ticket overlays (Q11).
type TicketVariableOverlayRepository interface {
	ListByTicket(ctx context.Context, ticketID string) ([]variable.Overlay, error)
	Upsert(ctx context.Context, o variable.Overlay) error
	Delete(ctx context.Context, ticketID, repositoryID, name string, target variable.ValueTarget) error
	// DeleteByTicket removes every overlay for a ticket (ticket delete cascade).
	DeleteByTicket(ctx context.Context, ticketID string) error
}
