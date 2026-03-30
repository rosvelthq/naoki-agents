package ports

import (
	"context"

	"naokiagents/core/domain/project"
)

type ProjectRegistry interface {
	Create(ctx context.Context, p *project.Project) error
	Get(ctx context.Context, id string) (*project.Project, error)
	GetByName(ctx context.Context, name string) (*project.Project, error)
	List(ctx context.Context) ([]*project.Project, error)
	Update(ctx context.Context, p *project.Project) error
	Delete(ctx context.Context, id string) error
	Upsert(ctx context.Context, p *project.Project) error

	FindByIssueTracker(ctx context.Context, trackerType, dashboardID string) (*project.Project, error)

	// Directives
	UpsertDirectives(ctx context.Context, projectID string, directives []project.Directive) error
	ListDirectives(ctx context.Context, projectID string) ([]project.Directive, error)
	DeleteDirectives(ctx context.Context, projectID string, refs map[string]bool) error
}
