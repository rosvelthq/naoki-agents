package postgresql_test

import (
	"context"
	"database/sql"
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
		WithArgs("my-project", "main", "org-1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("p-1"))

	id, err := r.Create(context.Background(), project.Project{
		Name: "my-project", BaseBranch: "main", OrganizationID: "org-1",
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
		WithArgs("my-project", "main", "org-1").
		WillReturnError(errors.New("db error"))

	_, err := r.Create(context.Background(), project.Project{
		Name: "my-project", BaseBranch: "main", OrganizationID: "org-1",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// GetByName
// ---------------------------------------------------------------------------

func TestGetByName_Found(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("SELECT id, name, base_branch, organization_id").
		WithArgs("org-1", "my-project").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "base_branch", "organization_id"}).
			AddRow("p-1", "my-project", "main", "org-1"))

	p, err := r.GetByName(context.Background(), "org-1", "my-project")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p == nil {
		t.Fatal("expected project, got nil")
	}
	if p.ID != "p-1" {
		t.Errorf("ID = %q, want %q", p.ID, "p-1")
	}
}

func TestGetByName_NotFound(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("SELECT id, name, base_branch, organization_id").
		WithArgs("org-1", "missing").
		WillReturnError(sql.ErrNoRows)

	p, err := r.GetByName(context.Background(), "org-1", "missing")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p != nil {
		t.Errorf("expected nil, got %v", p)
	}
}

func TestGetByName_DBError(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("SELECT id, name, base_branch, organization_id").
		WithArgs("org-1", "x").
		WillReturnError(errors.New("db error"))

	_, err := r.GetByName(context.Background(), "org-1", "x")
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

	mock.ExpectQuery("SELECT p.name").
		WithArgs("org-1").
		WillReturnRows(sqlmock.NewRows([]string{"name", "repos", "trackers"}).
			AddRow("proj-a", 2, 1).
			AddRow("proj-b", 0, 0))

	items, err := r.List(context.Background(), "org-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("len = %d, want 2", len(items))
	}
	if items[0].Name != "proj-a" || items[0].Repositories != 2 || items[0].IssTrackers != 1 {
		t.Errorf("items[0] = %+v", items[0])
	}
	if items[1].Repositories != 0 {
		t.Errorf("items[1].Repositories = %d, want 0", items[1].Repositories)
	}
}

func TestList_Empty(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("SELECT p.name").
		WithArgs("org-1").
		WillReturnRows(sqlmock.NewRows([]string{"name", "repos", "trackers"}))

	items, err := r.List(context.Background(), "org-1")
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

	mock.ExpectQuery("SELECT p.name").
		WithArgs("org-1").
		WillReturnError(errors.New("db error"))

	_, err := r.List(context.Background(), "org-1")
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

	mock.ExpectExec("INSERT INTO repositories").
		WithArgs("p-1", "/repo", "").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO repositories").
		WithArgs("p-1", "", "https://github.com/org/repo.git").
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := r.AddRepositories(context.Background(), []project.Repository{
		{ProjectID: "p-1", LocalPath: "/repo"},
		{ProjectID: "p-1", Remote: "https://github.com/org/repo.git"},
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

	mock.ExpectExec("INSERT INTO repositories").
		WithArgs("p-1", "/repo", "").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO repositories").
		WithArgs("p-1", "/dup", "").
		WillReturnError(errors.New("unique_violation"))

	err := r.AddRepositories(context.Background(), []project.Repository{
		{ProjectID: "p-1", LocalPath: "/repo"},
		{ProjectID: "p-1", LocalPath: "/dup"},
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

	mock.ExpectQuery("SELECT id, project_id, local_path, remote").
		WithArgs("p-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "project_id", "local_path", "remote"}).
			AddRow("r-1", "p-1", "/repo", ""))

	items, err := r.ListRepositories(context.Background(), "p-1")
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

	mock.ExpectQuery("SELECT id, project_id, local_path, remote").
		WithArgs("p-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "project_id", "local_path", "remote"}))

	items, err := r.ListRepositories(context.Background(), "p-1")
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
// AddIssTrackers
// ---------------------------------------------------------------------------

func TestAddIssTrackers_Success(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("INSERT INTO isstrackers").
		WithArgs("p-1", "jira", "J-1", false).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := r.AddIssTrackers(context.Background(), []project.IssTracker{
		{ProjectID: "p-1", Adapter: "jira", DashboardID: "J-1", Enabled: false},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestAddIssTrackers_Duplicate(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("INSERT INTO isstrackers").
		WithArgs("p-1", "jira", "J-1", false).
		WillReturnError(errors.New("unique_violation"))

	err := r.AddIssTrackers(context.Background(), []project.IssTracker{
		{ProjectID: "p-1", Adapter: "jira", DashboardID: "J-1", Enabled: false},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// ListIssTrackers
// ---------------------------------------------------------------------------

func TestListIssTrackers_Success(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("SELECT id, project_id, adapter, dashboard_id, enabled").
		WithArgs("p-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "project_id", "adapter", "dashboard_id", "enabled"}).
			AddRow("t-1", "p-1", "jira", "J-1", true))

	items, err := r.ListIssTrackers(context.Background(), "p-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("len = %d, want 1", len(items))
	}
	if !items[0].Enabled {
		t.Error("Enabled should be true")
	}
}

// ---------------------------------------------------------------------------
// RemoveIssTrackers
// ---------------------------------------------------------------------------

func TestRemoveIssTrackers_Success(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("DELETE FROM isstrackers").
		WithArgs("p-1", "jira", "J-1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := r.RemoveIssTrackers(context.Background(), "p-1", "jira", "J-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRemoveIssTrackers_DBError(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("DELETE FROM isstrackers").
		WithArgs("p-1", "jira", "J-1").
		WillReturnError(errors.New("db error"))

	err := r.RemoveIssTrackers(context.Background(), "p-1", "jira", "J-1")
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

	mock.ExpectExec("INSERT INTO directives").
		WithArgs("p-1", "COMMAND", "build", "make build").
		WillReturnResult(sqlmock.NewResult(0, 1))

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

	// ON CONFLICT DO UPDATE still returns rows affected = 1
	mock.ExpectExec("INSERT INTO directives").
		WithArgs("p-1", "COMMAND", "build", "make build v2").
		WillReturnResult(sqlmock.NewResult(0, 1))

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

	mock.ExpectExec("INSERT INTO directives").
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
		WithArgs("p-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "project_id", "kind", "name", "content"}).
			AddRow("d-1", "p-1", "COMMAND", "build", "make").
			AddRow("d-2", "p-1", "RULE", "no-push", "no force push"))

	items, err := r.ListDirectives(context.Background(), "p-1", nil)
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
		WithArgs("p-1", "COMMAND").
		WillReturnRows(sqlmock.NewRows([]string{"id", "project_id", "kind", "name", "content"}).
			AddRow("d-1", "p-1", "COMMAND", "build", "make"))

	items, err := r.ListDirectives(context.Background(), "p-1", &kind)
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
		WithArgs("p-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "project_id", "kind", "name", "content"}))

	items, err := r.ListDirectives(context.Background(), "p-1", nil)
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
		WithArgs("p-1").
		WillReturnError(errors.New("db error"))

	_, err := r.ListDirectives(context.Background(), "p-1", nil)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// RemoveDirectives
// ---------------------------------------------------------------------------

func TestRemoveDirectives_Success(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("DELETE FROM directives").
		WithArgs("p-1", "COMMAND", "build").
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := r.RemoveDirectives(context.Background(), "p-1", project.DirectiveCommand, "build")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRemoveDirectives_DBError(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("DELETE FROM directives").
		WithArgs("p-1", "COMMAND", "build").
		WillReturnError(errors.New("db error"))

	err := r.RemoveDirectives(context.Background(), "p-1", project.DirectiveCommand, "build")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
