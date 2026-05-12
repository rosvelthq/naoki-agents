package removeorgmember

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
	if cmd.OrganizationID == "" || cmd.AccountID == "" {
		return Response{}, fmt.Errorf("organization id and account id are required")
	}

	member, err := uc.orgs.GetMember(ctx, cmd.OrganizationID, cmd.AccountID)
	if err != nil {
		return Response{}, fmt.Errorf("get member: %w", err)
	}
	if member == nil {
		return Response{}, fmt.Errorf("member not found")
	}

	// Enforce: can't remove the last owner
	if member.IsOrganizationOwner {
		owners, err := uc.orgs.CountOwners(ctx, cmd.OrganizationID)
		if err != nil {
			return Response{}, fmt.Errorf("count owners: %w", err)
		}
		if owners <= 1 {
			return Response{}, fmt.Errorf("cannot remove the last owner")
		}
	}

	if err := uc.orgs.RemoveMember(ctx, cmd.OrganizationID, cmd.AccountID); err != nil {
		return Response{}, fmt.Errorf("remove member: %w", err)
	}

	return Response{}, nil
}
