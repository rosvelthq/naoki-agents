package login

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	auth  output.AuthProvider
	tx    output.TxManager
	accts output.AccountRepository
	orgs  output.OrganizationRepository
}

func NewUseCase(
	auth output.AuthProvider,
	tx output.TxManager,
	accts output.AccountRepository,
	orgs output.OrganizationRepository,
) *UseCase {
	return &UseCase{auth: auth, tx: tx, accts: accts, orgs: orgs}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	session, err := h.auth.Login(ctx, auth.Credentials{
		Email:    cmd.Email,
		Password: cmd.Password,
	})
	if err != nil {
		return Response{}, fmt.Errorf("login: %w", err)
	}

	exists, err := h.accts.Exists(ctx, session.User.ID)
	if err != nil {
		return Response{}, fmt.Errorf("check account: %w", err)
	}

	if !exists {
		if err := h.provisionAccount(ctx, session.User); err != nil {
			return Response{}, err
		}
	}

	return Response{
		AccessToken:  session.AccessToken,
		RefreshToken: session.RefreshToken,
		ExpiresIn:    session.ExpiresIn,
		AccountID:    session.User.ID,
	}, nil
}

func (h *UseCase) provisionAccount(ctx context.Context, user auth.Account) error {
	txCtx, tx, err := h.tx.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	acct := auth.Account{
		ID:    user.ID,
		Name:  user.Email,
		Email: user.Email,
	}
	if err := h.accts.Create(txCtx, acct); err != nil {
		return fmt.Errorf("create account: %w", err)
	}

	org := organization.Organization{
		Name:                 "Personal",
		AdministratorAccount: acct.ID,
	}
	orgID, err := h.orgs.Create(txCtx, org)
	if err != nil {
		return fmt.Errorf("create organization: %w", err)
	}

	if err := h.orgs.AddMember(txCtx, acct.ID, orgID); err != nil {
		return fmt.Errorf("add member: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	return nil
}
