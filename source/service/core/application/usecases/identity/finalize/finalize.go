package finalize

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/output"
)

type Response struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int
	AccountID    string
}

type Helper struct {
	tx    output.TxManager
	accts output.AccountRepository
	orgs  output.OrganizationRepository
}

func New(
	tx output.TxManager,
	accts output.AccountRepository,
	orgs output.OrganizationRepository,
) *Helper {
	return &Helper{tx: tx, accts: accts, orgs: orgs}
}

func (h *Helper) Finalize(ctx context.Context, session *auth.Session) (Response, error) {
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

func (h *Helper) provisionAccount(ctx context.Context, user auth.Account) error {
	txCtx, tx, err := h.tx.Begin(ctx)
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
	if err := h.accts.Create(txCtx, acct); err != nil {
		return fmt.Errorf("create account: %w", err)
	}

	org := organization.Organization{
		Name:             "Personal",
		Namespace:        "personal-" + acct.ID,
		CreatorAccountID: acct.ID,
	}
	orgID, err := h.orgs.Create(txCtx, org)
	if err != nil {
		return fmt.Errorf("create organization: %w", err)
	}

	if err := h.orgs.AddMember(txCtx, acct.ID, orgID); err != nil {
		return fmt.Errorf("add member: %w", err)
	}

	// Set the creator as owner.
	if err := h.orgs.UpdateMember(txCtx, organization.Member{
		OrganizationID:      orgID,
		AccountID:           acct.ID,
		IsOrganizationOwner: true,
		RoleID:              nil,
		Status:              "ACTIVE",
	}); err != nil {
		return fmt.Errorf("set owner: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	return nil
}
