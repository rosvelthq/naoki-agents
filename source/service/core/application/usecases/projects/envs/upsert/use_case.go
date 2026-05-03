package upsert

import (
	"context"
	"fmt"
	"regexp"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/projects/projecterrs"
	"naokiagents/service/core/domain/projectenv"
	"naokiagents/service/core/ports/output"
)

// envNameRE accepts shell-style identifiers: leading letter or
// underscore, then alphanumerics/underscores. Matches the convention
// used by NAOKIFILE WORKFLOWS.RUNTIME.ENVS keys.
var envNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type UseCase struct {
	projects output.ProjectRepository
	envs     output.ProjectEnvRepository
}

func NewUseCase(projects output.ProjectRepository, envs output.ProjectEnvRepository) *UseCase {
	return &UseCase{projects: projects, envs: envs}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if !envNameRE.MatchString(cmd.Name) {
		return Response{}, fmt.Errorf("invalid env name: %q", cmd.Name)
	}

	p, err := u.projects.GetByID(ctx, cmd.OrganizationID, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return Response{}, fmt.Errorf("%w: %s", projecterrs.ErrProjectNotFound, cmd.ProjectID)
	}

	if err := u.envs.Upsert(ctx, projectenv.Env{
		ProjectID: p.ID,
		Name:      cmd.Name,
		Value:     cmd.Value,
	}); err != nil {
		return Response{}, fmt.Errorf("upsert env: %w", err)
	}

	return Response{Name: cmd.Name, Value: cmd.Value}, nil
}
