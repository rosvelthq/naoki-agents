package output

import (
	"context"

	"naokiagents/service/core/domain/project"
)

type ProjectRepository interface {
	Create(ctx context.Context, p project.Project) (string, error)
	GetByName(ctx context.Context, organizationID, name string) (*project.Project, error)
	List(ctx context.Context, organizationID string) ([]project.Summary, error)
	Delete(ctx context.Context, organizationID, name string) error

	AddRepositories(ctx context.Context, repos []project.Repository) error
	ListRepositories(ctx context.Context, projectID string) ([]project.Repository, error)
	RemoveRepositories(ctx context.Context, projectID string, refs []string) error

	AddIssTrackers(ctx context.Context, trackers []project.IssTracker) error
	ListIssTrackers(ctx context.Context, projectID string) ([]project.IssTracker, error)
	RemoveIssTrackers(ctx context.Context, projectID string, adapter, dashboardID string) error

	UpsertDirectives(ctx context.Context, directives []project.Directive) error
	ListDirectives(ctx context.Context, projectID string, kind *project.DirectiveKind) ([]project.Directive, error)
	RemoveDirectives(ctx context.Context, projectID string, kind project.DirectiveKind, name string) error
}
