package remove_test

import (
	"context"
	"errors"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"testing"

	"naokiagents/service/core/application/usecases/organizations/resources/members/remove"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/organization"
)

func TestExecute_RemovesMember(t *testing.T) {
	var removedOrg, removedAcct string
	orgs := &testutil.MockOrganizationRepository{
		GetMemberFn: func(_ context.Context, orgID, accountID string) (*organization.Member, error) {
			return &organization.Member{OrganizationID: orgID, AccountID: accountID}, nil
		},
		RemoveMemberFn: func(_ context.Context, orgID, accountID string) error {
			removedOrg, removedAcct = orgID, accountID
			return nil
		},
	}
	prjMembers := &testutil.MockProjectMemberRepository{
		RemoveByOrganizationFn: func(_ context.Context, accountID string) error {
			if accountID != "a-1" {
				t.Fatalf("acct=%q", accountID)
			}
			return nil
		},
	}
	tx := &testutil.MockTx{CommitFn: func() error { return nil }, RollbackFn: func() error { return nil }}
	txMgr := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
			return ctx, tx, nil
		},
	}
	uc := remove.NewUseCase(orgs, prjMembers, txMgr, currentorganization.New("org-1"), &testutil.MockSubscriptionsService{})
	_, err := uc.Execute(context.Background(), remove.Command{AccountID: "a-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if removedOrg != "org-1" || removedAcct != "a-1" {
		t.Fatalf("removed %q / %q", removedOrg, removedAcct)
	}
}

func TestExecute_CannotRemoveLastOwner(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetMemberFn: func(_ context.Context, _, _ string) (*organization.Member, error) {
			return &organization.Member{IsOrganizationOwner: true}, nil
		},
		CountOwnersFn: func(_ context.Context, _ string) (int, error) { return 1, nil },
	}
	uc := remove.NewUseCase(orgs, &testutil.MockProjectMemberRepository{}, &testutil.MockTxManager{}, currentorganization.New("org-1"), &testutil.MockSubscriptionsService{})
	_, err := uc.Execute(context.Background(), remove.Command{AccountID: "a-1"})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_RollbackWhenSeatSyncEnqueueFails(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetMemberFn: func(_ context.Context, orgID, accountID string) (*organization.Member, error) {
			return &organization.Member{OrganizationID: orgID, AccountID: accountID}, nil
		},
		RemoveMemberFn: func(_ context.Context, _, _ string) error { return nil },
	}
	rolledBack := false
	tx := &testutil.MockTx{CommitFn: func() error { return nil }, RollbackFn: func() error { rolledBack = true; return nil }}
	txMgr := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) {
			return ctx, tx, nil
		},
	}
	billing := &testutil.MockSubscriptionsService{
		QueueSeatSyncFn: func(context.Context, string) error { return errors.New("enqueue failed") },
	}
	uc := remove.NewUseCase(orgs, &testutil.MockProjectMemberRepository{
		RemoveByOrganizationFn: func(context.Context, string) error { return nil },
	}, txMgr, currentorganization.New("org-1"), billing)
	_, err := uc.Execute(context.Background(), remove.Command{AccountID: "a-1"})
	if err == nil {
		t.Fatal("expected error")
	}
	if !rolledBack {
		t.Fatal("transaction should have been rolled back")
	}
}
