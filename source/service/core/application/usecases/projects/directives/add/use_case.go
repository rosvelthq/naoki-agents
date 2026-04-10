package add

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs     output.OrganizationRepository
	projects output.ProjectRepository
}

func NewUseCase(
	orgs output.OrganizationRepository,
	projects output.ProjectRepository,
) *UseCase {
	return &UseCase{orgs: orgs, projects: projects}
}

func (h *UseCase) Execute(ctx context.Context, cmd Command) (*Response, error) {
	org, err := h.orgs.GetByAccountID(ctx, cmd.AccountID)
	if err != nil {
		return nil, fmt.Errorf("get organization: %w", err)
	}
	if org == nil {
		return nil, fmt.Errorf("organization not found")
	}

	p, err := h.projects.GetByName(ctx, org.ID, cmd.ProjectName)
	if err != nil {
		return nil, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return nil, fmt.Errorf("project not found: %s", cmd.ProjectName)
	}

	directives := make([]project.Directive, len(cmd.Directives))
	for i, d := range cmd.Directives {
		directives[i] = project.Directive{
			ProjectID: p.ID,
			Kind:      d.Kind,
			Name:      d.Name,
			Content:   d.Content,
		}
	}

	if err := h.projects.UpsertDirectives(ctx, directives); err != nil {
		return nil, fmt.Errorf("upsert directives: %w", err)
	}

	items := make([]DirectiveItem, len(directives))
	for i, d := range directives {
		items[i] = DirectiveItem{
			Kind:    string(d.Kind),
			Name:    d.Name,
			Content: d.Content,
		}
	}

	return &Response{Directives: items}, nil
}
