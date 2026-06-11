package output

import (
	"context"

	"naokiagents/service/core/domain/organization"
)

type OrgDirectiveRepository interface {
	Create(ctx context.Context, directive organization.Directive) (string, error)
	GetByID(ctx context.Context, organizationID, id string) (*organization.Directive, error)
	ListByOrganization(ctx context.Context, organizationID string) ([]organization.Directive, error)
	Update(ctx context.Context, directive organization.Directive) error
	Delete(ctx context.Context, organizationID, id string) error
}
