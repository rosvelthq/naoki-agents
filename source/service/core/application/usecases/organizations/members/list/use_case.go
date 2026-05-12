package listorgmembers

import (
	"context"
	"fmt"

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
	members, err := uc.orgs.ListMembers(ctx, cmd.OrganizationID)
	if err != nil {
		return Response{}, fmt.Errorf("list members: %w", err)
	}
	return Response{Members: members}, nil
}
