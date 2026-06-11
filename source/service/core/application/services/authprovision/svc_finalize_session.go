package authprovision

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/organization"
)

func (s *service) FinalizeSession(ctx context.Context, session *auth.Session) (SessionResult, error) {
	exists, err := s.accts.Exists(ctx, session.User.ID)
	if err != nil {
		return SessionResult{}, fmt.Errorf("check account: %w", err)
	}

	if !exists {
		if err := s.provisionAccount(ctx, session.User); err != nil {
			return SessionResult{}, err
		}
	}

	return SessionResult{
		AccessToken:  session.AccessToken,
		RefreshToken: session.RefreshToken,
		ExpiresIn:    session.ExpiresIn,
		AccountID:    session.User.ID,
	}, nil
}

func (s *service) provisionAccount(ctx context.Context, user auth.Account) error {
	txCtx, tx, err := s.tx.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	acct := auth.Account{
		ID:    user.ID,
		RID:   user.ID,
		Name:  user.Email,
		Email: user.Email,
	}
	if err := s.accts.Create(txCtx, acct); err != nil {
		return fmt.Errorf("create account: %w", err)
	}

	org := organization.Organization{
		Name:             "Personal",
		Namespace:        "personal-" + acct.ID,
		CreatorAccountID: acct.ID,
	}
	orgID, err := s.orgs.Create(txCtx, org)
	if err != nil {
		return fmt.Errorf("create organization: %w", err)
	}

	if err := s.orgProvision.OnOrganizationCreated(txCtx, orgID, acct.ID); err != nil {
		return fmt.Errorf("provision organization: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	return nil
}
