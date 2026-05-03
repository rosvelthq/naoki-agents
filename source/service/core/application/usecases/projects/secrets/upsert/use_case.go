package upsert

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/projects/projecterrs"
	"naokiagents/service/core/ports/output"
)

var nameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type UseCase struct {
	projects output.ProjectRepository
	vault    output.ProjectSecretVault
}

func NewUseCase(projects output.ProjectRepository, vault output.ProjectSecretVault) *UseCase {
	return &UseCase{projects: projects, vault: vault}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if !nameRE.MatchString(cmd.Name) {
		return Response{}, fmt.Errorf("invalid secret name: %q", cmd.Name)
	}
	ref := strings.TrimSpace(cmd.Reference)
	if ref == "" {
		return Response{}, fmt.Errorf("reference is required")
	}
	if cmd.Value == "" {
		return Response{}, fmt.Errorf("value is required")
	}

	p, err := u.projects.GetByID(ctx, cmd.OrganizationID, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if p == nil {
		return Response{}, fmt.Errorf("%w: %s", projecterrs.ErrProjectNotFound, cmd.ProjectID)
	}

	if err := u.vault.Put(ctx, p.ID, cmd.Name, ref, cmd.Value); err != nil {
		return Response{}, fmt.Errorf("put secret: %w", err)
	}

	return Response{Name: cmd.Name, Reference: ref}, nil
}
