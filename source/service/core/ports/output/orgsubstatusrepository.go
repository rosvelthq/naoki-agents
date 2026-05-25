package output

import (
	"context"

	"naokiagents/service/core/domain/ticket"
)

// OrgSubStatusRepository persists organization-defined sublabels per
// status. The "builtin" sublabel (label == status string) is implicit
// and never stored.
type OrgSubStatusRepository interface {
	// Exists reports whether (organizationID, status, label) is a
	// registered org-defined sublabel.
	Exists(ctx context.Context, organizationID string, status ticket.Status, label string) (bool, error)
	// List returns all org-defined sublabels for (organizationID, status).
	// Does not include the implicit builtin label.
	List(ctx context.Context, organizationID string, status ticket.Status) ([]string, error)
	Create(ctx context.Context, organizationID string, status ticket.Status, label string) error
	Delete(ctx context.Context, organizationID string, status ticket.Status, label string) error
}
