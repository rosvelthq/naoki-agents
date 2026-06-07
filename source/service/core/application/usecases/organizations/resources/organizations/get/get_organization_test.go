package get_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/organizations/resources/organizations/get"
	"naokiagents/service/core/application/usecases/testutil"
	orgcommand "naokiagents/service/core/application/errors/orgcommand"
	"naokiagents/service/core/domain/organization"
)

func TestExecute_ReturnsOrganization(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByIDFn: func(_ context.Context, id string) (*organization.Organization, error) {
			if id != "org-1" {
				t.Fatalf("id = %q", id)
			}
			return &organization.Organization{ID: "org-1", Name: "Acme"}, nil
		},
	}
	uc := get.NewUseCase(orgs)
	resp, err := uc.Execute(context.Background(), get.Command{OrganizationID: "org-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Organization.ID != "org-1" || resp.Organization.Name != "Acme" {
		t.Fatalf("org = %#v", resp.Organization)
	}
}

func TestExecute_NotFound(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return nil, nil
		},
	}
	uc := get.NewUseCase(orgs)
	_, err := uc.Execute(context.Background(), get.Command{OrganizationID: "org-missing"})
	if !errors.Is(err, organization.ErrOrganizationNotFound) {
		t.Fatalf("expected ErrOrganizationNotFound, got %v", err)
	}
}

func TestExecute_EmptyOrganizationID(t *testing.T) {
	uc := get.NewUseCase(&testutil.MockOrganizationRepository{})
	_, err := uc.Execute(context.Background(), get.Command{})
	if !errors.Is(err, orgcommand.ErrOrganizationIDRequired) {
		t.Fatalf("expected ErrOrganizationIDRequired, got %v", err)
	}
}
