package output

import (
	"context"

	"naokiagents/service/core/domain/project"
)

type ProjectRepository interface {
	Create(ctx context.Context, p project.Project) (string, error)
	GetByID(ctx context.Context, projectID string) (*project.Project, error)
	List(ctx context.Context, offset, limit int) ([]project.Summary, int, error)
	Update(ctx context.Context, projectID, name string) error
	Delete(ctx context.Context, projectID string) error
	CountByOrganization(ctx context.Context, organizationID string) (int64, error)
}
