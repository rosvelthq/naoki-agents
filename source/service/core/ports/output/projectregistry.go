package output

import (
	"context"

	"naokiagents/service/core/domain/project"
)

type ProjectRepository interface {
	Create(ctx context.Context, p project.Project) (string, error)
	GetByID(ctx context.Context, organizationID, projectID string) (*project.Project, error)
	List(ctx context.Context, organizationID string, offset, limit int) ([]project.Summary, int, error)
	Delete(ctx context.Context, organizationID, projectID string) error

	AddRepositories(ctx context.Context, repos []project.Repository) error
	ListRepositories(ctx context.Context, projectID string, offset, limit int) ([]project.Repository, int, error)
	RemoveRepositories(ctx context.Context, projectID string, refs []string) error

	UpsertDirectives(ctx context.Context, directives []project.Directive) error
	ListDirectives(ctx context.Context, projectID string, kind *project.DirectiveKind, offset, limit int) ([]project.Directive, int, error)
	RemoveDirective(ctx context.Context, projectID, directiveID string) error
}
