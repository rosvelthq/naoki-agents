package accept_test

import (
	"context"
	"errors"
	"testing"
	"time"

	acceptinvite "naokiagents/service/core/application/usecases/organizations/capabilities/invites/accept"
	"naokiagents/service/core/application/usecases/testutil"
	organizationinvite "naokiagents/service/core/application/services/organizationinvite"
	"naokiagents/service/core/domain/invite"
	"naokiagents/service/core/domain/organization"
)

func setupMocks() (*testutil.MockOrganizationRepository, *testutil.MockInviteTokenRepository, *testutil.MockTxManager, *testutil.MockTx) {
	orgs := &testutil.MockOrganizationRepository{
		GetMemberFn:    func(_ context.Context, _, _ string) (*organization.Member, error) { return nil, nil },
		AddMemberFn:    func(_ context.Context, _, _ string) error { return nil },
		UpdateMemberFn: func(_ context.Context, _ organization.Member) error { return nil },
	}
	tokens := &testutil.MockInviteTokenRepository{
		GetByTokenFn: func(_ context.Context, _ string) (*invite.InviteToken, error) {
			return &invite.InviteToken{
				OrganizationID: "org-1",
				Email:          "a@b.com",
				RoleID:         "role-1",
				ExpiresAt:      time.Now().Add(24 * time.Hour),
				Used:           false,
			}, nil
		},
		MarkUsedFn: func(_ context.Context, _, _ string) (bool, error) { return true, nil },
	}
	tx := &testutil.MockTx{
		CommitFn:   func() error { return nil },
		RollbackFn: func() error { return nil },
	}
	txMgr := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
			return ctx, tx, nil
		},
	}
	return orgs, tokens, txMgr, tx
}

func TestExecute_Success(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	uc := acceptinvite.NewUseCase(orgs, organizationinvite.NewService(tokens), tokens, txMgr)
	resp, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token:        "tok-1",
		AccountID:    "a-1",
		AccountEmail: "a@b.com",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.OrganizationID != "org-1" {
		t.Fatalf("org ID = %q", resp.OrganizationID)
	}
}

func TestExecute_ExpiredToken(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	tokens.GetByTokenFn = func(_ context.Context, _ string) (*invite.InviteToken, error) {
		return &invite.InviteToken{
			OrganizationID: "org-1",
			Email:          "a@b.com",
			RoleID:         "role-1",
			ExpiresAt:      time.Now().Add(-1 * time.Hour),
			Used:           false,
		}, nil
	}
	uc := acceptinvite.NewUseCase(orgs, organizationinvite.NewService(tokens), tokens, txMgr)
	_, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token:        "tok-1",
		AccountID:    "a-1",
		AccountEmail: "a@b.com",
	})
	if err == nil {
		t.Fatal("expected error for expired token")
	}
}

func TestExecute_EmailCaseInsensitive(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	uc := acceptinvite.NewUseCase(orgs, organizationinvite.NewService(tokens), tokens, txMgr)
	// Token email is "a@b.com"; command email is "A@B.COM"
	resp, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token:        "tok-1",
		AccountID:    "a-1",
		AccountEmail: "A@B.COM",
	})
	if err != nil {
		t.Fatalf("email comparison should be case-insensitive: %v", err)
	}
	if resp.OrganizationID != "org-1" {
		t.Fatalf("org ID = %q", resp.OrganizationID)
	}
}

func TestExecute_EmailMismatchReturnsNotFound(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	uc := acceptinvite.NewUseCase(orgs, organizationinvite.NewService(tokens), tokens, txMgr)
	_, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token:        "tok-1",
		AccountID:    "a-1",
		AccountEmail: "other@b.com",
	})
	if !errors.Is(err, invite.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestExecute_AlreadyMember(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	orgs.GetMemberFn = func(_ context.Context, _, _ string) (*organization.Member, error) {
		return &organization.Member{Status: "ACTIVE"}, nil
	}
	uc := acceptinvite.NewUseCase(orgs, organizationinvite.NewService(tokens), tokens, txMgr)
	_, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token:        "tok-1",
		AccountID:    "a-1",
		AccountEmail: "a@b.com",
	})
	if !errors.Is(err, organization.ErrAlreadyMember) {
		t.Fatalf("expected ErrAlreadyMember, got %v", err)
	}
}

func TestExecute_AlreadyInvited_UpgradesToActive(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	updateCalled := false
	orgs.GetMemberFn = func(_ context.Context, _, _ string) (*organization.Member, error) {
		return &organization.Member{Status: "INVITED"}, nil
	}
	orgs.AddMemberFn = func(_ context.Context, _, _ string) error {
		t.Fatal("AddMember should not be called for INVITED member")
		return nil
	}
	orgs.UpdateMemberFn = func(_ context.Context, m organization.Member) error {
		if m.Status != "ACTIVE" {
			t.Fatal("status should be upgraded to ACTIVE")
		}
		updateCalled = true
		return nil
	}
	uc := acceptinvite.NewUseCase(orgs, organizationinvite.NewService(tokens), tokens, txMgr)
	_, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token:        "tok-1",
		AccountID:    "a-1",
		AccountEmail: "a@b.com",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !updateCalled {
		t.Fatal("UpdateMember should have been called to upgrade status")
	}
}

func TestExecute_DisabledAccount(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	orgs.GetMemberFn = func(_ context.Context, _, _ string) (*organization.Member, error) {
		return &organization.Member{Status: "DISABLED"}, nil
	}
	uc := acceptinvite.NewUseCase(orgs, organizationinvite.NewService(tokens), tokens, txMgr)
	_, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token:        "tok-1",
		AccountID:    "a-1",
		AccountEmail: "a@b.com",
	})
	if !errors.Is(err, organization.ErrAccountDisabled) {
		t.Fatalf("expected ErrAccountDisabled, got %v", err)
	}
}

func TestExecute_TokenAlreadyUsed(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	tokens.GetByTokenFn = func(_ context.Context, _ string) (*invite.InviteToken, error) {
		return &invite.InviteToken{
			OrganizationID: "org-1",
			Email:          "a@b.com",
			RoleID:         "role-1",
			ExpiresAt:      time.Now().Add(24 * time.Hour),
			Used:           true,
		}, nil
	}
	uc := acceptinvite.NewUseCase(orgs, organizationinvite.NewService(tokens), tokens, txMgr)
	_, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token:        "tok-1",
		AccountID:    "a-1",
		AccountEmail: "a@b.com",
	})
	if !errors.Is(err, invite.ErrAlreadyUsed) {
		t.Fatalf("expected ErrAlreadyUsed, got %v", err)
	}
}

func TestExecute_RollbackOnFailure(t *testing.T) {
	orgs, tokens, txMgr, _ := setupMocks()
	orgs.AddMemberFn = func(_ context.Context, _, _ string) error {
		return errors.New("db error")
	}
	rolledBack := false
	tx := &testutil.MockTx{
		CommitFn:   func() error { return nil },
		RollbackFn: func() error { rolledBack = true; return nil },
	}
	txMgr.BeginFn = func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
		return ctx, tx, nil
	}

	uc := acceptinvite.NewUseCase(orgs, organizationinvite.NewService(tokens), tokens, txMgr)
	_, err := uc.Execute(context.Background(), acceptinvite.Command{
		Token:        "tok-1",
		AccountID:    "a-1",
		AccountEmail: "a@b.com",
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if !rolledBack {
		t.Fatal("transaction should have been rolled back")
	}
}
