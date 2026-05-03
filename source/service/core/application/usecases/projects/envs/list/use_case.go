package list

import (
	"context"
	"fmt"
	"sort"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/projects/projecterrs"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	projects output.ProjectRepository
	envs     output.ProjectEnvRepository
}

func NewUseCase(projects output.ProjectRepository, envs output.ProjectEnvRepository) *UseCase {
	return &UseCase{projects: projects, envs: envs}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	p, err := u.projects.GetByID(ctx, cmd.OrganizationID, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return Response{}, fmt.Errorf("%w: %s", projecterrs.ErrProjectNotFound, cmd.ProjectID)
	}

	rows, err := u.envs.ListByProject(ctx, p.ID)
	if err != nil {
		return Response{}, fmt.Errorf("list envs: %w", err)
	}

	items := make([]EnvItem, len(rows))
	for i, e := range rows {
		items[i] = EnvItem{Name: e.Name, Value: e.Value}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })

	return Response{Envs: items}, nil
}
