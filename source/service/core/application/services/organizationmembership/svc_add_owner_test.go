package organizationmembership_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/services/organizationmembership"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/organization"
)

func TestAddOwnerMember(t *testing.T) {
	var added bool
	var ownerSet bool
	orgs := &testutil.MockOrganizationRepository{
		AddMemberFn: func(_ context.Context, accountID, orgID string) error {
			if accountID == "acct-1" && orgID == "org-1" {
				added = true
			}
			return nil
		},
		UpdateMemberFn: func(_ context.Context, m organization.Member) error {
			if m.OrganizationID == "org-1" && m.AccountID == "acct-1" && m.IsOrganizationOwner {
				ownerSet = true
			}
			return nil
		},
	}

	svc := organizationmembership.NewService(orgs)
	if err := svc.AddOwnerMember(context.Background(), "org-1", "acct-1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !added || !ownerSet {
		t.Fatalf("added=%v ownerSet=%v", added, ownerSet)
	}
}
