package delete_test

import (
	"context"
	"errors"
	"testing"

	deleteproject "naokiagents/service/core/application/usecases/projects/resources/projects/delete"
	"naokiagents/service/core/application/usecases/testutil"
)

func TestExecute_HappyPath(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		DeleteFn: func(_ context.Context, _, _ string) error { return nil },
	}
	uc := deleteproject.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), deleteproject.Command{
		OrganizationID: "org-1", ProjectID: "p-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestExecute_DeleteFails(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		DeleteFn: func(_ context.Context, _, _ string) error {
			return errors.New("not found")
		},
	}
	uc := deleteproject.NewUseCase(projects)

	_, err := uc.Execute(context.Background(), deleteproject.Command{
		OrganizationID: "org-1", ProjectID: "p-1",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
