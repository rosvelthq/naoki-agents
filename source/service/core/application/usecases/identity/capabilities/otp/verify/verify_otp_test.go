package verify_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/services/authprovision"
	"naokiagents/service/core/application/services/organizationmembership"
	"naokiagents/service/core/application/usecases/identity/capabilities/otp/verify"
	"naokiagents/service/core/application/usecases/testutil"
	domainauth "naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/organization"
)

func testSession() *domainauth.Session {
	return &domainauth.Session{
		AccessToken: "access", RefreshToken: "refresh", ExpiresIn: 3600,
		User: domainauth.Account{ID: "a-1", Email: "alice@example.com"},
	}
}

func TestExecute_HappyPath(t *testing.T) {
	auth := &testutil.MockAuthProvider{
		VerifyEmailOTPFn: func(_ context.Context, email, code string) (*domainauth.Session, error) {
			if email != "alice@example.com" || code != "123456" {
				t.Fatalf("email=%q code=%q", email, code)
			}
			return testSession(), nil
		},
	}
	accts := &testutil.MockAccountRepository{
		ExistsFn: func(_ context.Context, _ string) (bool, error) { return true, nil },
	}
	orgs := &testutil.MockOrganizationRepository{}
	uc := verify.NewUseCase(auth, authprovision.NewService(&testutil.MockTxManager{}, accts, orgs, organizationmembership.NewService(orgs)))
	resp, err := uc.Execute(context.Background(), verify.Command{
		Email: "alice@example.com",
		Code:  "123456",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.AccessToken != "access" || resp.AccountID != "a-1" {
		t.Fatalf("resp = %#v", resp)
	}
}

func TestExecute_VerifyFails(t *testing.T) {
	auth := &testutil.MockAuthProvider{
		VerifyEmailOTPFn: func(_ context.Context, _, _ string) (*domainauth.Session, error) {
			return nil, errors.New("invalid otp")
		},
	}
	uc := verify.NewUseCase(auth, authprovision.NewService(nil, nil, nil, organizationmembership.NewService(nil)))
	_, err := uc.Execute(context.Background(), verify.Command{Email: "a@b.com", Code: "000000"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_ProvisionsNewAccount(t *testing.T) {
	auth := &testutil.MockAuthProvider{
		VerifyEmailOTPFn: func(_ context.Context, _, _ string) (*domainauth.Session, error) {
			return testSession(), nil
		},
	}
	accts := &testutil.MockAccountRepository{
		ExistsFn: func(_ context.Context, _ string) (bool, error) { return false, nil },
		CreateFn: func(_ context.Context, _ domainauth.Account) error { return nil },
	}
	orgs := &testutil.MockOrganizationRepository{
		CreateFn:    func(_ context.Context, _ organization.Organization) (string, error) { return "org-1", nil },
		AddMemberFn: func(_ context.Context, _, _ string) error { return nil },
		UpdateMemberFn: func(_ context.Context, _ organization.Member) error { return nil },
	}
	tx := &testutil.MockTx{CommitFn: func() error { return nil }, RollbackFn: func() error { return nil }}
	txMgr := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
			return ctx, tx, nil
		},
	}
	uc := verify.NewUseCase(auth, authprovision.NewService(txMgr, accts, orgs, organizationmembership.NewService(orgs)))
	resp, err := uc.Execute(context.Background(), verify.Command{Email: "alice@example.com", Code: "123456"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.AccountID != "a-1" {
		t.Fatalf("accountID = %q", resp.AccountID)
	}
}
