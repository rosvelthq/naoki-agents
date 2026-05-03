package list

import (
	"context"
	"fmt"
	"sort"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/projects/projecterrs"
	"naokiagents/service/core/ports/output"
)

// UseCase returns secret metadata only — never cleartext. The vault's
// Resolve path is the only code path that exposes values, and it is
// reserved for the runtime resolver at job start.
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

	rows, err := u.vault.ListMetadata(ctx, p.ID)
	if err != nil {
		return Response{}, fmt.Errorf("list secret metadata: %w", err)
	}

	items := make([]SecretItem, len(rows))
	for i, s := range rows {
		items[i] = SecretItem{
			Name:      s.Name,
			Reference: s.Reference,
			KeyID:     s.KeyID,
			CreatedAt: s.CreatedAt,
			RotatedAt: s.RotatedAt,
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })

	return Response{Secrets: items}, nil
}
