package login_test

import (
	"context"
	"errors"
	"testing"

	loginaccount "naokiagents/service/core/application/usecases/accounts/login"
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

func TestExecute_ExistingAccount(t *testing.T) {
	auth := &testutil.MockAuthProvider{
		LoginFn: func(_ context.Context, _ domainauth.Credentials) (*domainauth.Session, error) {
			return testSession(), nil
		},
	}
	orgs := &testutil.MockOrganizationRepository{}
	acctCreated := false
	accts := &testutil.MockAccountRepository{
		ExistsFn: func(_ context.Context, _ string) (bool, error) {
			return true, nil
		},
		CreateFn: func(_ context.Context, _ domainauth.Account) error {
			acctCreated = true
			return nil
		},
	}
	tx := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
			return ctx, &testutil.MockTx{CommitFn: func() error { return nil }, RollbackFn: func() error { return nil }}, nil
		},
	}

	uc := loginaccount.NewUseCase(auth, tx, accts, orgs)
	resp, err := uc.Execute(context.Background(), loginaccount.Command{
		Email: "alice@example.com", Password: "s3cret",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.AccessToken != "access" {
		t.Errorf("AccessToken = %q, want %q", resp.AccessToken, "access")
	}
	if acctCreated {
		t.Error("account should not have been created for existing user")
	}
}

func TestExecute_NewAccount(t *testing.T) {
	auth := &testutil.MockAuthProvider{
		LoginFn: func(_ context.Context, _ domainauth.Credentials) (*domainauth.Session, error) {
			return testSession(), nil
		},
	}
	orgs := &testutil.MockOrganizationRepository{
		CreateFn: func(_ context.Context, _ organization.Organization) (string, error) {
			return "org-new", nil
		},
		AddMemberFn: func(_ context.Context, _, _ string) error {
			return nil
		},
	}
	acctCreated := false
	accts := &testutil.MockAccountRepository{
		ExistsFn: func(_ context.Context, _ string) (bool, error) {
			return false, nil
		},
		CreateFn: func(_ context.Context, a domainauth.Account) error {
			acctCreated = true
			if a.ID != "a-1" {
				t.Errorf("Account.ID = %q, want %q", a.ID, "a-1")
			}
			return nil
		},
	}
	tx := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
			return ctx, &testutil.MockTx{CommitFn: func() error { return nil }, RollbackFn: func() error { return nil }}, nil
		},
	}

	uc := loginaccount.NewUseCase(auth, tx, accts, orgs)
	resp, err := uc.Execute(context.Background(), loginaccount.Command{
		Email: "alice@example.com", Password: "s3cret",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !acctCreated {
		t.Error("account should have been created for new user")
	}
	if resp.AccountID != "a-1" {
		t.Errorf("AccountID = %q, want %q", resp.AccountID, "a-1")
	}
}

func TestExecute_LoginFails(t *testing.T) {
	auth := &testutil.MockAuthProvider{
		LoginFn: func(_ context.Context, _ domainauth.Credentials) (*domainauth.Session, error) {
			return nil, errors.New("invalid credentials")
		},
	}
	uc := loginaccount.NewUseCase(auth, nil, nil, nil)
	_, err := uc.Execute(context.Background(), loginaccount.Command{
		Email: "alice@example.com", Password: "wrong",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_AccountCreationFails(t *testing.T) {
	auth := &testutil.MockAuthProvider{
		LoginFn: func(_ context.Context, _ domainauth.Credentials) (*domainauth.Session, error) {
			return testSession(), nil
		},
	}
	orgs := &testutil.MockOrganizationRepository{}
	accts := &testutil.MockAccountRepository{
		ExistsFn: func(_ context.Context, _ string) (bool, error) {
			return false, nil
		},
		CreateFn: func(_ context.Context, _ domainauth.Account) error {
			return errors.New("duplicate key")
		},
	}
	tx := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
			return ctx, &testutil.MockTx{CommitFn: func() error { return nil }, RollbackFn: func() error { return nil }}, nil
		},
	}

	uc := loginaccount.NewUseCase(auth, tx, accts, orgs)
	_, err := uc.Execute(context.Background(), loginaccount.Command{
		Email: "alice@example.com", Password: "s3cret",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
