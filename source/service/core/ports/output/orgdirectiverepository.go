package output

import (
	"context"

	"naokiagents/service/core/domain/organization"
)

type OrgDirectiveRepository interface {
	Create(ctx context.Context, directive organization.Directive) (string, error)
	GetByID(ctx context.Context, id string) (*organization.Directive, error)
	ListByOrganization(ctx context.Context) ([]organization.Directive, error)
	Update(ctx context.Context, directive organization.Directive) error
	Delete(ctx context.Context, id string) error
}
