package updateorganization

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs output.OrganizationRepository
}

func NewUseCase(orgs output.OrganizationRepository) *UseCase {
	return &UseCase{orgs: orgs}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" {
		return Response{}, fmt.Errorf("organization id is required")
	}
	name := strings.TrimSpace(cmd.Name)
	if name == "" {
		return Response{}, fmt.Errorf("name is required")
	}

	org, err := uc.orgs.GetByID(ctx, cmd.OrganizationID)
	if err != nil {
		return Response{}, fmt.Errorf("get organization: %w", err)
	}
	if org == nil {
		return Response{}, fmt.Errorf("organization not found")
	}

	org.Name = name
	if err := uc.orgs.Update(ctx, *org); err != nil {
		return Response{}, fmt.Errorf("update organization: %w", err)
	}

	return Response{Organization: *org}, nil
}
