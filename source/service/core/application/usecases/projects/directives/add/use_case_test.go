package add_test

import (
	"context"
	"errors"
	"testing"

	adddirectives "naokiagents/service/core/application/usecases/projects/directives/add"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/project"
)

func orgFound() *testutil.MockOrganizationRepository {
	return &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return &organization.Organization{ID: "org-1"}, nil
		},
	}
}

func TestExecute_HappyPath(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByNameFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
		UpsertDirectivesFn: func(_ context.Context, _ []project.Directive) error { return nil },
	}
	uc := adddirectives.NewUseCase(orgFound(), projects)

	resp, err := uc.Execute(context.Background(), adddirectives.Command{
		AccountID:   "a-1",
		ProjectName: "my-project",
		Directives: []adddirectives.DirectiveRef{
			{Kind: project.DirectiveCommand, Name: "build", Content: "make build"},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Directives) != 1 {
		t.Fatalf("len(Directives) = %d, want 1", len(resp.Directives))
	}
	if resp.Directives[0].Kind != "COMMAND" {
		t.Errorf("Kind = %q, want %q", resp.Directives[0].Kind, "COMMAND")
	}
	if resp.Directives[0].Name != "build" {
		t.Errorf("Name = %q, want %q", resp.Directives[0].Name, "build")
	}
}

func TestExecute_OrgLookupError(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return nil, errors.New("db connection lost")
		},
	}
	uc := adddirectives.NewUseCase(orgs, &testutil.MockProjectRepository{})

	_, err := uc.Execute(context.Background(), adddirectives.Command{
		AccountID: "a-1", ProjectName: "my-project",
		Directives: []adddirectives.DirectiveRef{{Kind: project.DirectiveCommand, Name: "build", Content: "x"}},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_OrgNotFound(t *testing.T) {
	orgs := &testutil.MockOrganizationRepository{
		GetByAccountIDFn: func(_ context.Context, _ string) (*organization.Organization, error) {
			return nil, nil
		},
	}
	uc := adddirectives.NewUseCase(orgs, &testutil.MockProjectRepository{})

	_, err := uc.Execute(context.Background(), adddirectives.Command{
		AccountID: "a-1", ProjectName: "my-project",
		Directives: []adddirectives.DirectiveRef{{Kind: project.DirectiveCommand, Name: "build", Content: "x"}},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_GetByNameError(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByNameFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return nil, errors.New("db error")
		},
	}
	uc := adddirectives.NewUseCase(orgFound(), projects)

	_, err := uc.Execute(context.Background(), adddirectives.Command{
		AccountID: "a-1", ProjectName: "my-project",
		Directives: []adddirectives.DirectiveRef{{Kind: project.DirectiveCommand, Name: "build", Content: "x"}},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_ProjectNotFound(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByNameFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return nil, nil
		},
	}
	uc := adddirectives.NewUseCase(orgFound(), projects)

	_, err := uc.Execute(context.Background(), adddirectives.Command{
		AccountID: "a-1", ProjectName: "missing",
		Directives: []adddirectives.DirectiveRef{{Kind: project.DirectiveCommand, Name: "build", Content: "x"}},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestExecute_UpsertFails(t *testing.T) {
	projects := &testutil.MockProjectRepository{
		GetByNameFn: func(_ context.Context, _, _ string) (*project.Project, error) {
			return &project.Project{ID: "p-1"}, nil
		},
		UpsertDirectivesFn: func(_ context.Context, _ []project.Directive) error {
			return errors.New("upsert failed")
		},
	}
	uc := adddirectives.NewUseCase(orgFound(), projects)

	_, err := uc.Execute(context.Background(), adddirectives.Command{
		AccountID: "a-1", ProjectName: "my-project",
		Directives: []adddirectives.DirectiveRef{{Kind: project.DirectiveCommand, Name: "build", Content: "x"}},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
