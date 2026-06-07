package update_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/organizations/resources/organizations/update"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/organization"
)

func TestExecute_UpdatesName(t *testing.T) {
	var updatedName string
	orgs := &testutil.MockOrganizationRepository{
		GetByIDFn: func(_ context.Context, id string) (*organization.Organization, error) {
			return &organization.Organization{ID: id, Name: "Old"}, nil
		},
		UpdateFn: func(_ context.Context, org organization.Organization) error {
			updatedName = org.Name
			return nil
		},
	}
	uc := update.NewUseCase(orgs)
	resp, err := uc.Execute(context.Background(), update.Command{
		OrganizationID: "org-1",
		Name:           "  New Name  ",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if updatedName != "New Name" {
		t.Fatalf("updated name = %q", updatedName)
	}
	if resp.Organization.Name != "New Name" {
		t.Fatalf("response name = %q", resp.Organization.Name)
	}
}

func TestExecute_EmptyName(t *testing.T) {
	uc := update.NewUseCase(&testutil.MockOrganizationRepository{})
	_, err := uc.Execute(context.Background(), update.Command{
		OrganizationID: "org-1",
		Name:           "   ",
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestExecute_NotFound(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return nil, nil
		},
	}
	uc := update.NewUseCase(orgs)
	_, err := uc.Execute(context.Background(), update.Command{
		OrganizationID: "org-1",
		Name:           "Acme",
	})
	if err == nil {
		t.Fatal("expected error")
	}
}
