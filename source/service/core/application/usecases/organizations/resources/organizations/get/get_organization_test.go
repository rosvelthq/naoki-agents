package get_test

import (
	"context"
	"errors"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"testing"

	objectstorage "naokiagents/service/core/application/services/storage/objectstorage"
	"naokiagents/service/core/application/usecases/organizations/resources/organizations/get"
	"naokiagents/service/core/application/usecases/testutil"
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
	uc := get.NewUseCase(orgs, &testutil.MockOrganizationLogoPointer{}, objectstorage.NoopService{}, currentorganization.New("org-1"))
	resp, err := uc.Execute(context.Background(), get.Command{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Organization.ID != "org-1" || resp.Organization.Name != "Acme" {
		t.Fatalf("org = %#v", resp.Organization)
	}
	if resp.LogoSignedURL != "" {
		t.Fatalf("expected no logo URL without storage, got %q", resp.LogoSignedURL)
	}
}

func TestExecute_EmbedsLogoSignedURL(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return &organization.Organization{ID: "org-1", Name: "Acme"}, nil
		},
	}
	logo := &testutil.MockOrganizationLogoPointer{
		GetFn: func(_ context.Context, orgID string) (string, error) {
			if orgID != "org-1" {
				t.Fatalf("orgID = %q", orgID)
			}
			return "obj-logo", nil
		},
	}
	images := &testutil.MockObjectStorageService{
		SignedURLFn: func(_ context.Context, objectID string) (string, error) {
			return "https://signed/" + objectID, nil
		},
	}
	uc := get.NewUseCase(orgs, logo, images, currentorganization.New("org-1"))
	resp, err := uc.Execute(context.Background(), get.Command{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.LogoSignedURL != "https://signed/obj-logo" {
		t.Fatalf("logo URL = %q", resp.LogoSignedURL)
	}
}

func TestExecute_NotFound(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return nil, nil
		},
	}
	uc := get.NewUseCase(orgs, &testutil.MockOrganizationLogoPointer{}, objectstorage.NoopService{}, currentorganization.New("org-1"))
	_, err := uc.Execute(context.Background(), get.Command{})
	if !errors.Is(err, organization.ErrOrganizationNotFound) {
		t.Fatalf("expected ErrOrganizationNotFound, got %v", err)
	}
}
