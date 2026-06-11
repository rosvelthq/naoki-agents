package create_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/services/organizationprovision"
	"naokiagents/service/core/application/usecases/organizations/resources/organizations/create"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/organization"
)

func testOrgProvision(orgs *testutil.MockOrganizationRepository) organizationprovision.Service {
	return testutil.NewOrganizationProvision(orgs)
}

func TestExecute_CreatesOrgWithOwnerInTransaction(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		CreateFn: func(_ context.Context, org organization.Organization) (string, error) {
			if org.Name != "Acme" {
				t.Fatalf("name = %q", org.Name)
			}
			return "org-1", nil
		},
		AddMemberFn: func(_ context.Context, accountID, organizationID string) error {
			return nil
		},
		UpdateMemberFn: func(_ context.Context, m organization.Member) error {
			if !m.IsOrganizationOwner {
				t.Fatal("creator must be owner")
			}
			return nil
		},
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

	uc := create.NewUseCase(orgs, txMgr, testOrgProvision(orgs))
	resp, err := uc.Execute(context.Background(), create.Command{
		AccountID: "a-1",
		Name:      "Acme",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Organization.ID != "org-1" {
		t.Fatalf("org ID = %q", resp.Organization.ID)
	}
}

func TestExecute_RollbackOnCreateFailure(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		CreateFn: func(_ context.Context, _ organization.Organization) (string, error) {
			return "", testutil.ErrTest
		},
	}

	rolledBack := false
	tx := &testutil.MockTx{
		CommitFn:   func() error { return nil },
		RollbackFn: func() error { rolledBack = true; return nil },
	}
	txMgr := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
			return ctx, tx, nil
		},
	}

	uc := create.NewUseCase(orgs, txMgr, testOrgProvision(orgs))
	_, err := uc.Execute(context.Background(), create.Command{
		AccountID: "a-1",
		Name:      "Acme",
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if !rolledBack {
		t.Fatal("transaction was not rolled back on failure")
	}
}

func TestExecute_NamespaceDefault(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		CreateFn: func(_ context.Context, org organization.Organization) (string, error) {
			if org.Namespace != "acme" {
				t.Fatalf("expected slugified namespace 'acme', got %q", org.Namespace)
			}
			return "org-1", nil
		},
		AddMemberFn:    func(_ context.Context, _, _ string) error { return nil },
		UpdateMemberFn: func(_ context.Context, _ organization.Member) error { return nil },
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

	uc := create.NewUseCase(orgs, txMgr, testOrgProvision(orgs))
	_, err := uc.Execute(context.Background(), create.Command{
		AccountID: "a-1",
		Name:      "Acme",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
