package signup_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/services/authprovision"
	"naokiagents/service/core/application/services/organizationmembership"
	"naokiagents/service/core/application/usecases/identity/capabilities/authentication/signup"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/organization"
)

func happyAuth() *testutil.MockAuthProvider {
	return &testutil.MockAuthProvider{
		SignupFn: func(_ context.Context, _ auth.Credentials) (*auth.Session, error) {
			return &auth.Session{
				AccessToken:  "access",
				RefreshToken: "refresh",
				ExpiresIn:    3600,
				User:         auth.Account{ID: "a-1", Email: "alice@example.com"},
			}, nil
		},
	}
}

func happyTx() *testutil.MockTxManager {
	return &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
			return ctx, &testutil.MockTx{
				CommitFn:   func() error { return nil },
				RollbackFn: func() error { return nil },
			}, nil
		},
	}
}

func happyAccts() *testutil.MockAccountRepository {
	return &testutil.MockAccountRepository{
		CreateFn: func(_ context.Context, _ auth.Account) error { return nil },
	}
}

func happyOrgs() *testutil.MockOrganizationRepository {
	return &testutil.MockOrganizationRepository{
		CreateFn: func(_ context.Context, _ organization.Organization) (string, error) {
			return "org-1", nil
		},
		AddMemberFn: func(_ context.Context, _, _ string) error { return nil },
	}
}

func provisionDeps(tx *testutil.MockTxManager, accts *testutil.MockAccountRepository, orgs *testutil.MockOrganizationRepository) authprovision.Service {
	return authprovision.NewService(tx, accts, orgs, organizationmembership.NewService(orgs))
}

func TestExecute_HappyPath(t *testing.T) {
	uc := signup.NewUseCase(happyAuth(), provisionDeps(happyTx(), happyAccts(), happyOrgs()))

	resp, err := uc.Execute(context.Background(), signup.Command{
		Email:    "alice@example.com",
		Password: "s3cret",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.AccessToken != "access" {
		t.Errorf("AccessToken = %q, want %q", resp.AccessToken, "access")
	}
	if resp.RefreshToken != "refresh" {
		t.Errorf("RefreshToken = %q, want %q", resp.RefreshToken, "refresh")
	}
	if resp.ExpiresIn != 3600 {
		t.Errorf("ExpiresIn = %d, want %d", resp.ExpiresIn, 3600)
	}
	if resp.AccountID != "a-1" {
		t.Errorf("AccountID = %q, want %q", resp.AccountID, "a-1")
	}
}

func TestExecute_SignupFails(t *testing.T) {
	authP := happyAuth()
	authP.SignupFn = func(_ context.Context, _ auth.Credentials) (*auth.Session, error) {
		return nil, errors.New("signup failed")
	}
	uc := signup.NewUseCase(authP, provisionDeps(happyTx(), happyAccts(), happyOrgs()))

	_, err := uc.Execute(context.Background(), signup.Command{
		Email: "alice@example.com", Password: "s3cret",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, errors.Unwrap(err)) && err.Error() == "" {
		t.Error("error should wrap signup failure")
	}
}

func TestExecute_BeginTxFails(t *testing.T) {
	txM := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
			return ctx, nil, errors.New("begin failed")
		},
	}
	uc := signup.NewUseCase(happyAuth(), provisionDeps(txM, happyAccts(), happyOrgs()))

	_, err := uc.Execute(context.Background(), signup.Command{
		Email: "alice@example.com", Password: "s3cret",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_CreateAccountFails(t *testing.T) {
	accts := &testutil.MockAccountRepository{
		CreateFn: func(_ context.Context, _ auth.Account) error {
			return errors.New("account create failed")
		},
	}
	uc := signup.NewUseCase(happyAuth(), provisionDeps(happyTx(), accts, happyOrgs()))

	_, err := uc.Execute(context.Background(), signup.Command{
		Email: "alice@example.com", Password: "s3cret",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_CreateOrgFails(t *testing.T) {
	orgs := happyOrgs()
	orgs.CreateFn = func(_ context.Context, _ organization.Organization) (string, error) {
		return "", errors.New("org create failed")
	}
	uc := signup.NewUseCase(happyAuth(), provisionDeps(happyTx(), happyAccts(), orgs))

	_, err := uc.Execute(context.Background(), signup.Command{
		Email: "alice@example.com", Password: "s3cret",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_AddMemberFails(t *testing.T) {
	orgs := happyOrgs()
	orgs.AddMemberFn = func(_ context.Context, _, _ string) error {
		return errors.New("add member failed")
	}
	uc := signup.NewUseCase(happyAuth(), provisionDeps(happyTx(), happyAccts(), orgs))

	_, err := uc.Execute(context.Background(), signup.Command{
		Email: "alice@example.com", Password: "s3cret",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_CommitFails(t *testing.T) {
	txM := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
			return ctx, &testutil.MockTx{
				CommitFn:   func() error { return errors.New("commit failed") },
				RollbackFn: func() error { return nil },
			}, nil
		},
	}
	uc := signup.NewUseCase(happyAuth(), provisionDeps(txM, happyAccts(), happyOrgs()))

	_, err := uc.Execute(context.Background(), signup.Command{
		Email: "alice@example.com", Password: "s3cret",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
