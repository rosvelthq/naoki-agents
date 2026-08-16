package accept

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/invite"
	"naokiagents/service/core/domain/organization"
)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.AccountID == "" {
		return Response{}, fmt.Errorf("%w", invite.ErrAuthRequired)
	}

	it, err := uc.invites.LoadPendingForAccount(ctx, cmd.Token, cmd.AccountEmail)
	if err != nil {
		return Response{}, err
	}

	existing, err := uc.orgs.GetMember(ctx, it.OrganizationID, cmd.AccountID)
	if err != nil {
		return Response{}, fmt.Errorf("check existing member: %w", err)
	}
	if existing != nil {
		switch existing.Status {
		case "ACTIVE":
			return Response{}, fmt.Errorf("%w", organization.ErrAlreadyMember)
		case "DISABLED":
			return Response{}, fmt.Errorf("%w", organization.ErrAccountDisabled)
		}
	}

	if err := uc.entitlements.Check(ctx, interfaces.EntitlementCheck{
		OrganizationID: it.OrganizationID,
		Feature:        billing.FeatureSeats,
		Requested:      1,
	}); err != nil {
		return Response{}, err
	}

	txCtx, tx, err := uc.txMgr.Begin(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	claimed, err := uc.tokens.MarkUsed(txCtx, cmd.Token, cmd.AccountID)
	if err != nil {
		return Response{}, fmt.Errorf("mark token used: %w", err)
	}
	if !claimed {
		return Response{}, fmt.Errorf("%w", invite.ErrAlreadyUsed)
	}

	if existing == nil {
		if err := uc.orgs.AddMember(txCtx, cmd.AccountID, it.OrganizationID); err != nil {
			return Response{}, fmt.Errorf("add member: %w", err)
		}
	}

	roleID := it.RoleID
	member := organization.Member{
		AccountID:      cmd.AccountID,
		OrganizationID: it.OrganizationID,
		RoleID:         &roleID,
		Status:         "ACTIVE",
	}
	if err := uc.orgs.UpdateMember(txCtx, member); err != nil {
		return Response{}, fmt.Errorf("update member role: %w", err)
	}

	if err := uc.billing.QueueSeatSync(txCtx, it.OrganizationID); err != nil {
		return Response{}, fmt.Errorf("queue seat sync: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return Response{}, fmt.Errorf("commit tx: %w", err)
	}

	return Response{OrganizationID: it.OrganizationID}, nil
}
