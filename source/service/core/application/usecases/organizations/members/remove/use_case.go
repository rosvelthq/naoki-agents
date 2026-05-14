package removeorgmember

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs       output.OrganizationRepository
	prjMembers output.ProjectMemberRepository
	txMgr      output.TxManager
}

func NewUseCase(orgs output.OrganizationRepository, prjMembers output.ProjectMemberRepository, txMgr output.TxManager) *UseCase {
	return &UseCase{orgs: orgs, prjMembers: prjMembers, txMgr: txMgr}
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

	// Revoke all project memberships + org membership in a single transaction.
	txCtx, tx, err := uc.txMgr.Begin(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := uc.prjMembers.RemoveByOrganization(txCtx, cmd.OrganizationID, cmd.AccountID); err != nil {
		return Response{}, fmt.Errorf("remove project memberships: %w", err)
	}

	if err := uc.orgs.RemoveMember(txCtx, cmd.OrganizationID, cmd.AccountID); err != nil {
		return Response{}, fmt.Errorf("remove member: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return Response{}, fmt.Errorf("commit tx: %w", err)
	}

	return Response{}, nil
}
