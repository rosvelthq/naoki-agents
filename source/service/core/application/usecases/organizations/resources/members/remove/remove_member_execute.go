package remove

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

	if member.IsOrganizationOwner {
		owners, err := uc.orgs.CountOwners(ctx, orgID)
		if err != nil {
			return Response{}, fmt.Errorf("count owners: %w", err)
		}
		if owners <= 1 {
			return Response{}, fmt.Errorf("%w", domorganization.ErrCannotRemoveLastOwner)
		}
	}

	txCtx, tx, err := uc.txMgr.Begin(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := uc.prjMembers.RemoveByOrganization(txCtx, cmd.AccountID); err != nil {
		return Response{}, fmt.Errorf("remove project memberships: %w", err)
	}

	if err := uc.orgs.RemoveMember(txCtx, orgID, cmd.AccountID); err != nil {
		return Response{}, fmt.Errorf("remove member: %w", err)
	}

	if err := uc.billing.QueueSeatSync(txCtx, orgID); err != nil {
		return Response{}, fmt.Errorf("queue seat sync: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return Response{}, fmt.Errorf("commit tx: %w", err)
	}

	return Response{}, nil
}
