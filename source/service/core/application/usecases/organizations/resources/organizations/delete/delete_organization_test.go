package delete_test

import (
	"context"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"testing"

	"naokiagents/service/core/application/usecases/organizations/resources/organizations/delete"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/organization"
)

func TestExecute_DeletesOrganization(t *testing.T) {
	var deletedID string
	orgs := &testutil.MockOrganizationRepository{
		GetByIDFn: func(_ context.Context, id string) (*organization.Organization, error) {
			return &organization.Organization{ID: id, Name: "Acme"}, nil
		},
		HasActiveProjectsFn: func(_ context.Context, _ string) (bool, error) { return false, nil },
		DeleteFn: func(_ context.Context, id string) error {
			deletedID = id
			return nil
		},
	}
	uc := delete.NewUseCase(orgs, currentorganization.New("org-1"))
	resp, err := uc.Execute(context.Background(), delete.Command{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if deletedID != "org-1" {
		t.Fatalf("deletedID = %q", deletedID)
	}
	if resp.Warning != "" {
		t.Fatalf("warning = %q", resp.Warning)
	}
}

func TestExecute_WarningWhenActiveProjects(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByIDFn: func(_ context.Context, id string) (*organization.Organization, error) {
			return &organization.Organization{ID: id}, nil
		},
		HasActiveProjectsFn: func(_ context.Context, _ string) (bool, error) { return true, nil },
		DeleteFn:            func(_ context.Context, _ string) error { return nil },
	}
	uc := delete.NewUseCase(orgs, currentorganization.New("org-1"))
	resp, err := uc.Execute(context.Background(), delete.Command{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Warning == "" {
		t.Fatal("expected warning")
	}
}

func TestExecute_NotFound(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return nil, nil
		},
	}
	uc := delete.NewUseCase(orgs, currentorganization.New("org-1"))
	_, err := uc.Execute(context.Background(), delete.Command{})
	if err == nil {
		t.Fatal("expected error")
	}
}
