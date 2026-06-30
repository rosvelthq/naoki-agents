package update_test

import (
	"context"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"testing"

	"naokiagents/service/core/application/usecases/organizations/resources/members/update"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/organization"
)

func boolPtr(v bool) *bool    { return &v }
func strPtr(v string) *string { return &v }

func TestExecute_PromoteToOwner(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetMemberFn: func(_ context.Context, orgID, accountID string) (*organization.Member, error) {
			return &organization.Member{OrganizationID: orgID, AccountID: accountID, RoleID: strPtr("role-1")}, nil
		},
		UpdateMemberFn: func(_ context.Context, m organization.Member) error {
			if !m.IsOrganizationOwner || m.RoleID != nil {
				t.Fatalf("member = %#v", m)
			}
			return nil
		},
	}
	uc := update.NewUseCase(orgs, currentorganization.New("org-1"))
	resp, err := uc.Execute(context.Background(), update.Command{
		AccountID:           "a-1",
		IsOrganizationOwner: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !resp.Member.IsOrganizationOwner {
		t.Fatal("expected owner")
	}
}

func TestExecute_CannotRemoveLastOwner(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetMemberFn: func(_ context.Context, _, _ string) (*organization.Member, error) {
			return &organization.Member{IsOrganizationOwner: true}, nil
		},
		CountOwnersFn: func(_ context.Context, _ string) (int, error) { return 1, nil },
	}
	uc := update.NewUseCase(orgs, currentorganization.New("org-1"))
	_, err := uc.Execute(context.Background(), update.Command{
		AccountID:           "a-1",
		IsOrganizationOwner: boolPtr(false),
		RoleID:              strPtr("role-1"),
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_MemberNotFound(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetMemberFn: func(_ context.Context, _, _ string) (*organization.Member, error) {
			return nil, nil
		},
	}
	uc := update.NewUseCase(orgs, currentorganization.New("org-1"))
	_, err := uc.Execute(context.Background(), update.Command{
		AccountID: "a-1",
	})
	if err == nil {
		t.Fatal("expected error")
	}
}
