package getlogo_test

import (
	"context"
	"testing"

	currentorganization "naokiagents/service/core/application/services/currentorganization"
	get "naokiagents/service/core/application/usecases/organizations/resources/organizations/getlogo"
	"naokiagents/service/core/application/usecases/testutil"
)

func TestGetLogo_NoLogo(t *testing.T) {
	uc := get.NewUseCase(&testutil.MockObjectStorageService{}, &testutil.MockOrganizationLogoPointer{}, currentorganization.New("org-1"))
	resp, err := uc.Execute(context.Background(), get.Command{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.HasLogo {
		t.Fatal("expected no logo")
	}
}

func TestGetLogo_Signs(t *testing.T) {
	objects := &testutil.MockObjectStorageService{
		SignedURLFn: func(_ context.Context, id string) (string, error) { return "https://s/" + id, nil },
	}
	ptr := &testutil.MockOrganizationLogoPointer{
		GetFn: func(_ context.Context, _ string) (string, error) { return "obj-1", nil },
	}
	uc := get.NewUseCase(objects, ptr, currentorganization.New("org-1"))
	resp, err := uc.Execute(context.Background(), get.Command{})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.HasLogo || resp.SignedURL != "https://s/obj-1" {
		t.Fatalf("resp=%+v", resp)
	}
}
