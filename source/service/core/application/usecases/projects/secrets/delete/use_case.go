package delete

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/projects/projecterrs"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	projects output.ProjectRepository
	vault    output.ProjectSecretVault
}

func NewUseCase(projects output.ProjectRepository, vault output.ProjectSecretVault) *UseCase {
	return &UseCase{projects: projects, vault: vault}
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

	if err := u.vault.Delete(ctx, p.ID, cmd.Name); err != nil {
		return Response{}, fmt.Errorf("delete secret: %w", err)
	}

	return Response{}, nil
}
