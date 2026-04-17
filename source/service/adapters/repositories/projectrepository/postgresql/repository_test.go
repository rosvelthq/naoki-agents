package postgresql_test

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/projectrepository/postgresql"
	"naokiagents/service/core/domain/project"
	pg "naokiagents/service/infrastructure/postgresql"
)

func setup(t *testing.T) (*repo.Repository, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	return repo.NewRepository(pg.New(db)), mock, func() { db.Close() }
}

// ---------------------------------------------------------------------------
// Create
// ---------------------------------------------------------------------------

func TestCreate_Success(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("INSERT INTO projects").
		WithArgs("my-project", "org-1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("p-1"))

	id, err := r.Create(context.Background(), project.Project{
		Name: "my-project", OrganizationID: "org-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != "p-1" {
		t.Errorf("id = %q, want %q", id, "p-1")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestCreate_DBError(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("INSERT INTO projects").
		WithArgs("my-project", "org-1").
		WillReturnError(errors.New("db error"))

	_, err := r.Create(context.Background(), project.Project{
		Name: "my-project", OrganizationID: "org-1",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// List
// ---------------------------------------------------------------------------

func TestList_WithResults(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("SELECT p.id").
		WithArgs("org-1", 0, 0).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "repos", "total"}).
			AddRow("id-a", "proj-a", 2, 2).
			AddRow("id-b", "proj-b", 0, 2))

	items, _, err := r.List(context.Background(), "org-1", 0, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("len = %d, want 2", len(items))
	}
	if items[0].ID != "id-a" || items[0].Name != "proj-a" || items[0].Repositories != 2 {
		t.Errorf("items[0] = %+v", items[0])
	}
	if items[1].Repositories != 0 {
		t.Errorf("items[1].Repositories = %d, want 0", items[1].Repositories)
	}
}

func TestList_Empty(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("SELECT p.id").
		WithArgs("org-1", 0, 0).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "repos", "total"}))

	items, _, err := r.List(context.Background(), "org-1", 0, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if items != nil && len(items) != 0 {
		t.Errorf("expected nil/empty, got %v", items)
	}
}

func TestList_DBError(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("SELECT p.id").
		WithArgs("org-1", 0, 0).
		WillReturnError(errors.New("db error"))

	_, _, err := r.List(context.Background(), "org-1", 0, 0)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// Delete
// ---------------------------------------------------------------------------

func TestDelete_Success(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("DELETE FROM projects").
		WithArgs("org-1", "my-project").
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := r.Delete(context.Background(), "org-1", "my-project")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDelete_NotFound(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("DELETE FROM projects").
		WithArgs("org-1", "missing").
		WillReturnResult(sqlmock.NewResult(0, 0))

	err := r.Delete(context.Background(), "org-1", "missing")
	if err == nil {
		t.Fatal("expected error for rows affected = 0")
	}
}

func TestDelete_DBError(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("DELETE FROM projects").
		WithArgs("org-1", "x").
		WillReturnError(errors.New("db error"))

	err := r.Delete(context.Background(), "org-1", "x")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// AddRepositories
// ---------------------------------------------------------------------------

func TestAddRepositories_Success(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("INSERT INTO repositories").
		WithArgs("p-1", "/repo", "", "main").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("r-1"))
	mock.ExpectQuery("INSERT INTO repositories").
		WithArgs("p-1", "", "https://github.com/org/repo.git", "main").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("r-2"))

	err := r.AddRepositories(context.Background(), []project.Repository{
		{ProjectID: "p-1", LocalPath: "/repo", BaseBranch: "main"},
		{ProjectID: "p-1", Remote: "https://github.com/org/repo.git", BaseBranch: "main"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestAddRepositories_PartialFailure(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("INSERT INTO repositories").
		WithArgs("p-1", "/repo", "", "main").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("r-1"))
	mock.ExpectQuery("INSERT INTO repositories").
		WithArgs("p-1", "/dup", "", "main").
		WillReturnError(errors.New("unique_violation"))

	err := r.AddRepositories(context.Background(), []project.Repository{
		{ProjectID: "p-1", LocalPath: "/repo", BaseBranch: "main"},
		{ProjectID: "p-1", LocalPath: "/dup", BaseBranch: "main"},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// ListRepositories
// ---------------------------------------------------------------------------

func TestListRepositories_Success(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("SELECT id, project_id, local_path, remote, base_branch").
		WithArgs("p-1", 0, 0).
		WillReturnRows(sqlmock.NewRows([]string{"id", "project_id", "local_path", "remote", "base_branch", "total"}).
			AddRow("r-1", "p-1", "/repo", "", "main", 1))

	items, _, err := r.ListRepositories(context.Background(), "p-1", 0, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("len = %d, want 1", len(items))
	}
	if items[0].LocalPath != "/repo" {
		t.Errorf("LocalPath = %q, want %q", items[0].LocalPath, "/repo")
	}
}

func TestListRepositories_Empty(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("SELECT id, project_id, local_path, remote, base_branch").
		WithArgs("p-1", 0, 0).
		WillReturnRows(sqlmock.NewRows([]string{"id", "project_id", "local_path", "remote", "base_branch", "total"}))

	items, _, err := r.ListRepositories(context.Background(), "p-1", 0, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if items != nil && len(items) != 0 {
		t.Errorf("expected nil/empty, got %v", items)
	}
}

// ---------------------------------------------------------------------------
// RemoveRepositories
// ---------------------------------------------------------------------------

func TestRemoveRepositories_ByLocalPath(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("DELETE FROM repositories").
		WithArgs("p-1", "/repo").
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := r.RemoveRepositories(context.Background(), "p-1", []string{"/repo"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRemoveRepositories_ByRemote(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("DELETE FROM repositories").
		WithArgs("p-1", "https://github.com/org/repo.git").
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := r.RemoveRepositories(context.Background(), "p-1", []string{"https://github.com/org/repo.git"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRemoveRepositories_DBError(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("DELETE FROM repositories").
		WithArgs("p-1", "/repo").
		WillReturnError(errors.New("db error"))

	err := r.RemoveRepositories(context.Background(), "p-1", []string{"/repo"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// UpsertDirectives
// ---------------------------------------------------------------------------

func TestUpsertDirectives_Insert(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("INSERT INTO directives").
		WithArgs("p-1", "COMMAND", "build", "make build").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("d-1"))

	err := r.UpsertDirectives(context.Background(), []project.Directive{
		{ProjectID: "p-1", Kind: project.DirectiveCommand, Name: "build", Content: "make build"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpsertDirectives_Conflict(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

		mock.ExpectQuery("INSERT INTO directives").
		WithArgs("p-1", "COMMAND", "build", "make build v2").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("d-1"))

	err := r.UpsertDirectives(context.Background(), []project.Directive{
		{ProjectID: "p-1", Kind: project.DirectiveCommand, Name: "build", Content: "make build v2"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestUpsertDirectives_DBError(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("INSERT INTO directives").
		WithArgs("p-1", "COMMAND", "build", "x").
		WillReturnError(errors.New("db error"))

	err := r.UpsertDirectives(context.Background(), []project.Directive{
		{ProjectID: "p-1", Kind: project.DirectiveCommand, Name: "build", Content: "x"},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// ListDirectives
// ---------------------------------------------------------------------------

func TestListDirectives_NoFilter(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("SELECT id, project_id, kind, name, content").
		WithArgs("p-1", 0, 0).
		WillReturnRows(sqlmock.NewRows([]string{"id", "project_id", "kind", "name", "content", "total"}).
			AddRow("d-1", "p-1", "COMMAND", "build", "make", 2).
			AddRow("d-2", "p-1", "RULE", "no-push", "no force push", 2))

	items, _, err := r.ListDirectives(context.Background(), "p-1", nil, 0, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("len = %d, want 2", len(items))
	}
}

func TestListDirectives_WithKind(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	kind := project.DirectiveCommand
	mock.ExpectQuery("SELECT id, project_id, kind, name, content").
		WithArgs("p-1", "COMMAND", 0, 0).
		WillReturnRows(sqlmock.NewRows([]string{"id", "project_id", "kind", "name", "content", "total"}).
			AddRow("d-1", "p-1", "COMMAND", "build", "make", 1))

	items, _, err := r.ListDirectives(context.Background(), "p-1", &kind, 0, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("len = %d, want 1", len(items))
	}
	if items[0].Kind != project.DirectiveCommand {
		t.Errorf("Kind = %q, want %q", items[0].Kind, project.DirectiveCommand)
	}
}

func TestListDirectives_Empty(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("SELECT id, project_id, kind, name, content").
		WithArgs("p-1", 0, 0).
		WillReturnRows(sqlmock.NewRows([]string{"id", "project_id", "kind", "name", "content", "total"}))

	items, _, err := r.ListDirectives(context.Background(), "p-1", nil, 0, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if items != nil && len(items) != 0 {
		t.Errorf("expected nil/empty, got %v", items)
	}
}

func TestListDirectives_DBError(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("SELECT id, project_id, kind, name, content").
		WithArgs("p-1", 0, 0).
		WillReturnError(errors.New("db error"))

	_, _, err := r.ListDirectives(context.Background(), "p-1", nil, 0, 0)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// RemoveDirective
// ---------------------------------------------------------------------------

func TestRemoveDirective_Success(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("DELETE FROM directives").
		WithArgs("p-1", "d-1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := r.RemoveDirective(context.Background(), "p-1", "d-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRemoveDirective_NotFound(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("DELETE FROM directives").
		WithArgs("p-1", "d-missing").
		WillReturnResult(sqlmock.NewResult(0, 0))

	err := r.RemoveDirective(context.Background(), "p-1", "d-missing")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestRemoveDirective_DBError(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("DELETE FROM directives").
		WithArgs("p-1", "d-1").
		WillReturnError(errors.New("db error"))

	err := r.RemoveDirective(context.Background(), "p-1", "d-1")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
