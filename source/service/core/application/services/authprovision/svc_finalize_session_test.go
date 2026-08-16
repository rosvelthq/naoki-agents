package authprovision_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/services/authprovision"
	"naokiagents/service/core/application/services/organizationmembership"
	"naokiagents/service/core/application/services/organizationprovision"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/output"
)

func testSession() *auth.Session {
	return &auth.Session{
		AccessToken:  "at",
		RefreshToken: "rt",
		ExpiresIn:    3600,
		User:         auth.Account{ID: "user-1", Email: "a@b.com"},
	}
}

func testOrgProvision(t *testing.T, orgs *testutil.MockOrganizationRepository) organizationprovision.Service {
	var agentCreated bool
	agents := &testutil.MockOrgAgentRepository{
		CreateFn: func(_ context.Context, ag organization.Agent) (string, error) {
			agentCreated = true
			if ag.OrganizationID != "org-1" {
				t.Fatalf("agent org = %q", ag.OrganizationID)
			}
			return "agent-1", nil
		},
	}
	t.Cleanup(func() {
		if !agentCreated {
			t.Error("default catalog hook did not create agent")
		}
	})
	return organizationprovision.NewService(organizationmembership.NewService(orgs), func(string) output.OrgAgentRepository {
		return agents
	}, &testutil.MockBucketRepository{}, &testutil.MockSubscriptionsService{})
}

func TestFinalizeSession_NewAccount_CreatesOrgWithOwner(t *testing.T) {
	accts := &testutil.MockAccountRepository{
		ExistsFn: func(_ context.Context, _ string) (bool, error) { return false, nil },
		CreateFn: func(_ context.Context, a auth.Account) error {
			if a.ID != "user-1" {
				t.Fatalf("account ID = %q", a.ID)
			}
			return nil
		},
	}

	var orgCreated bool
	var memberAdded bool
	var ownerSet bool

	orgs := &testutil.MockOrganizationRepository{
		CreateFn: func(_ context.Context, org organization.Organization) (string, error) {
			orgCreated = true
			return "org-1", nil
		},
		AddMemberFn: func(_ context.Context, accountID, organizationID string) error {
			if accountID == "user-1" && organizationID == "org-1" {
				memberAdded = true
			}
			return nil
		},
		UpdateMemberFn: func(_ context.Context, m organization.Member) error {
			if m.IsOrganizationOwner && m.OrganizationID == "org-1" && m.AccountID == "user-1" {
				ownerSet = true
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

	svc := authprovision.NewService(txMgr, accts, orgs, testOrgProvision(t, orgs))
	_, err := svc.FinalizeSession(context.Background(), testSession())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !orgCreated {
		t.Fatal("org was not created")
	}
	if !memberAdded {
		t.Fatal("member was not added")
	}
	if !ownerSet {
		t.Fatal("owner flag was not set — UpdateMember must be called with IsOrganizationOwner=true")
	}
}

func TestFinalizeSession_ExistingAccount_NoProvisioning(t *testing.T) {
	accts := &testutil.MockAccountRepository{
		ExistsFn: func(_ context.Context, _ string) (bool, error) { return true, nil },
	}
	txMgr := &testutil.MockTxManager{}
	orgs := &testutil.MockOrganizationRepository{}

	svc := authprovision.NewService(txMgr, accts, orgs, organizationprovision.NewService(
		organizationmembership.NewService(orgs),
		func(string) output.OrgAgentRepository { return &testutil.MockOrgAgentRepository{} },
		&testutil.MockBucketRepository{},
		&testutil.MockSubscriptionsService{},
	))
	resp, err := svc.FinalizeSession(context.Background(), testSession())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.AccountID != "user-1" {
		t.Fatalf("accountID = %q", resp.AccountID)
	}
}
