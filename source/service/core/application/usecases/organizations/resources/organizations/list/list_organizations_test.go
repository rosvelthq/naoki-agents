package list_test

import (
	"context"
	"errors"
	"testing"

	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	"naokiagents/service/core/application/usecases/organizations/resources/organizations/list"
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
	uc := list.NewUseCase(orgs)
	resp, err := uc.Execute(context.Background(), list.Command{AccountID: "a-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Items) != 1 || resp.Items[0].ID != "o-1" {
		t.Fatalf("items = %#v", resp.Items)
	}
}

func TestExecute_EmptyAccountID(t *testing.T) {
	uc := list.NewUseCase(&testutil.MockOrganizationRepository{})
	_, err := uc.Execute(context.Background(), list.Command{})
	if !errors.Is(err, orgcommand.ErrAccountIDRequired) {
		t.Fatalf("expected ErrAccountIDRequired, got %v", err)
	}
}
