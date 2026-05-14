package acceptinvite

import (
	"context"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs   output.OrganizationRepository
	tokens output.InviteTokenRepository
	txMgr  output.TxManager
}

func NewUseCase(
	orgs output.OrganizationRepository,
	tokens output.InviteTokenRepository,
	txMgr output.TxManager,
) *UseCase {
	return &UseCase{orgs: orgs, tokens: tokens, txMgr: txMgr}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (uc *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.Token == "" {
		return Response{}, fmt.Errorf("%w", ErrTokenRequired)
	}
	if cmd.AccountID == "" {
		return Response{}, fmt.Errorf("%w", ErrAuthRequired)
	}

	it, err := uc.tokens.GetByToken(ctx, cmd.Token)
	if err != nil {
		return Response{}, fmt.Errorf("get invite token: %w", err)
	}
	if it == nil {
		return Response{}, fmt.Errorf("%w", ErrNotFound)
	}
	if it.Used {
		return Response{}, fmt.Errorf("%w", ErrAlreadyUsed)
	}
	if time.Now().After(it.ExpiresAt) {
		return Response{}, fmt.Errorf("%w", ErrExpired)
	}
	if !strings.EqualFold(cmd.AccountEmail, it.Email) {
		return Response{}, fmt.Errorf("%w", ErrEmailMismatch)
	}

	// Check whether the account already has a membership row.
	existing, err := uc.orgs.GetMember(ctx, it.OrganizationID, cmd.AccountID)
	if err != nil {
		return Response{}, fmt.Errorf("check existing member: %w", err)
	}
	if existing != nil {
		switch existing.Status {
		case "ACTIVE":
			return Response{}, fmt.Errorf("%w", ErrAlreadyMember)
		case "DISABLED":
			return Response{}, fmt.Errorf("%w", ErrAccountDisabled)
		}
		// INVITED: proceed and upgrade to ACTIVE (skip AddMember below).
	}

	// Run token claim + member insert/update in a single transaction.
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
		return Response{}, fmt.Errorf("%w", ErrAlreadyUsed)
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

	if err := tx.Commit(); err != nil {
		return Response{}, fmt.Errorf("commit tx: %w", err)
	}

	return Response{OrganizationID: it.OrganizationID}, nil
}
