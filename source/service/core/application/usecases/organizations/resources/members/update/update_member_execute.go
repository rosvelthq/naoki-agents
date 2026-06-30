package update

import (
	"context"
	"fmt"

	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	domorganization "naokiagents/service/core/domain/organization"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.AccountID == "" {
		return Response{}, fmt.Errorf("%w", orgcommand.ErrMemberIDsRequired)
	}

	orgID := uc.currentOrg.ID()
	member, err := uc.orgs.GetMember(ctx, orgID, cmd.AccountID)
	if err != nil {
		return Response{}, fmt.Errorf("get member: %w", err)
	}
	if member == nil {
		return Response{}, fmt.Errorf("%w", domorganization.ErrMemberNotFound)
	}

	wasOwner := member.IsOrganizationOwner

	if cmd.IsOrganizationOwner != nil {
		if *cmd.IsOrganizationOwner {
			member.IsOrganizationOwner = true
			member.RoleID = nil
		} else {
			if cmd.RoleID == nil && member.RoleID == nil {
				return Response{}, fmt.Errorf("%w", domorganization.ErrMustAssignRoleWhenRemovingOwner)
			}
			owners, err := uc.orgs.CountOwners(ctx, orgID)
			if err != nil {
				return Response{}, fmt.Errorf("count owners: %w", err)
			}
			if owners <= 1 && wasOwner {
				return Response{}, fmt.Errorf("%w", domorganization.ErrCannotRemoveLastOwner)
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
