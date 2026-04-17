package add

import (
	"context"
	"fmt"
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/domain/project"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	projects output.ProjectRepository
}

func NewUseCase(
	projects output.ProjectRepository,
) *UseCase {
	return &UseCase{projects: projects}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	p, err := h.projects.GetByID(ctx, cmd.OrganizationID, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return Response{}, fmt.Errorf("project not found: %s", cmd.ProjectID)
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
		return Response{}, fmt.Errorf("upsert directives: %w", err)
	}

	items := make([]DirectiveItem, len(directives))
	for i, d := range directives {
		items[i] = DirectiveItem{
			ID:      d.ID,
			Kind:    string(d.Kind),
			Name:    d.Name,
			Content: d.Content,
		}
	}

	return Response{Directives: items}, nil
}
