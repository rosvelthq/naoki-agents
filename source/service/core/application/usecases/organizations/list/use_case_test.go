package listorganizations_test

import (
	"context"
	"testing"

	listorganizations "naokiagents/service/core/application/usecases/organizations/list"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/organization"
)

func TestExecute_ReturnsItems(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		ListByAccountFn: func(_ context.Context, accountID string) ([]organization.OrganizationWithMembership, error) {
			if accountID != "a-1" {
				t.Fatalf("accountID = %q", accountID)
			}
			return []organization.OrganizationWithMembership{
				{Organization: organization.Organization{ID: "o-1", Name: "Personal", CreatorAccountID: "a-1"}},
			}, nil
		},
	}
	uc := listorganizations.NewUseCase(orgs)
	resp, err := uc.Execute(context.Background(), listorganizations.Command{AccountID: "a-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Items) != 1 || resp.Items[0].ID != "o-1" {
		t.Fatalf("items = %#v", resp.Items)
	}
}

func TestExecute_EmptyAccountID(t *testing.T) {
	uc := listorganizations.NewUseCase(&testutil.MockOrganizationRepository{})
	_, err := uc.Execute(context.Background(), listorganizations.Command{})
	if err == nil {
		t.Fatal("expected error")
	}
}
