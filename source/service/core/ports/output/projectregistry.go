package output

import (
	"context"

	"naokiagents/service/core/domain/project"
)

type ProjectRepository interface {
	Create(ctx context.Context, p project.Project) (string, error)
	GetByID(ctx context.Context, organizationID, projectID string) (*project.Project, error)
	GetOrgIDByProjectID(ctx context.Context, projectID string) (string, error)
	List(ctx context.Context, organizationID string, offset, limit int) ([]project.Summary, int, error)
	Update(ctx context.Context, organizationID, projectID, name string) error
	Delete(ctx context.Context, organizationID, projectID string) error
}
