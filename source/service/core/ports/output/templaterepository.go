package output

import (
	"context"

	"naokiagents/service/core/domain/template"
)

// TemplateRepository persists and queries marketplace templates.
type TemplateRepository interface {
	Create(ctx context.Context, t template.Template) (string, error)
	GetByID(ctx context.Context, id string) (*template.Template, error)
	GetLatestByPackageID(ctx context.Context, packageID string) (*template.Template, error)
	GetByPackageIDAndVersion(ctx context.Context, packageID string, version int) (*template.Template, error)
	ListLatest(ctx context.Context, stacksFilter template.Stacks, offset, limit int) ([]template.Template, int, error)
	ListVersions(ctx context.Context, packageID string) ([]template.Template, error)
	Deprecate(ctx context.Context, packageID string) error
}
