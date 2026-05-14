package updateorgmember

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

	wasOwner := member.IsOrganizationOwner

	if cmd.IsOrganizationOwner != nil {
		if *cmd.IsOrganizationOwner {
			member.IsOrganizationOwner = true
			member.RoleID = nil
		} else {
			if cmd.RoleID == nil && member.RoleID == nil {
				return Response{}, fmt.Errorf("must assign a role when removing owner status")
			}
			// Prevent removing the last owner
			owners, err := uc.orgs.CountOwners(ctx, cmd.OrganizationID)
			if err != nil {
				return Response{}, fmt.Errorf("count owners: %w", err)
			}
			if owners <= 1 && wasOwner {
				return Response{}, fmt.Errorf("cannot remove the last owner")
			}
			member.IsOrganizationOwner = false
		}
	}

	if cmd.RoleID != nil {
		member.RoleID = cmd.RoleID
	}

	if err := uc.orgs.UpdateMember(ctx, *member); err != nil {
		return Response{}, fmt.Errorf("update member: %w", err)
	}

	return Response{Member: *member}, nil
}
