package list_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/organizations/resources/members/list"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/organization"
)

func TestExecute_ReturnsMembersWithEmails(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		ListMembersFn: func(_ context.Context, orgID string) ([]organization.Member, error) {
			if orgID != "org-1" {
				t.Fatalf("orgID = %q", orgID)
			}
			return []organization.Member{
				{OrganizationID: "org-1", AccountID: "a-1"},
			}, nil
		},
	}
	accts := &testutil.MockAccountRepository{
		GetEmailsByAccountIDsFn: func(_ context.Context, ids []string) (map[string]string, error) {
			if len(ids) != 1 || ids[0] != "a-1" {
				t.Fatalf("ids = %v", ids)
			}
			return map[string]string{"a-1": "alice@example.com"}, nil
		},
	}
	uc := list.NewUseCase(orgs, accts)
	resp, err := uc.Execute(context.Background(), list.Command{OrganizationID: "org-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Members) != 1 || resp.Members[0].Email != "alice@example.com" {
		t.Fatalf("members = %#v", resp.Members)
	}
}

func TestExecute_EmptyOrganizationID(t *testing.T) {
	uc := list.NewUseCase(&testutil.MockOrganizationRepository{}, &testutil.MockAccountRepository{})
	_, err := uc.Execute(context.Background(), list.Command{})
	if err == nil {
		t.Fatal("expected error")
	}
}
