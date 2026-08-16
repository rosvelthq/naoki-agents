package postgresql_test

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/projectrepository/postgresql"
	"naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/domain/project"
	pg "naokiagents/service/infrastructure/postgresql"
)

const testOrgID = "test-org-id"

func setup(t *testing.T) (*repo.Repository, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	return repo.NewRepository(pg.New(db), currentorganization.New(testOrgID)), mock, func() { db.Close() }
}

// Create

func TestCreate_Success(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("INSERT INTO prj_projects").
		WithArgs("my-project", "", testOrgID).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("p-1"))

	id, err := r.Create(context.Background(), project.Project{
		Name: "my-project", OrganizationID: testOrgID,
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

	mock.ExpectQuery("INSERT INTO prj_projects").
		WithArgs("my-project", "", testOrgID).
		WillReturnError(errors.New("db error"))

	_, err := r.Create(context.Background(), project.Project{
		Name: "my-project", OrganizationID: testOrgID,
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// List

func TestList_WithResults(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("SELECT p.id").
		WithArgs(testOrgID, 0, 0).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "repos", "total"}).
			AddRow("id-a", "proj-a", 2, 2).
			AddRow("id-b", "proj-b", 0, 2))

	items, _, err := r.List(context.Background(), 0, 0)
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
		WithArgs(testOrgID, 0, 0).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "repos", "total"}))

	items, _, err := r.List(context.Background(), 0, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 0 {
		t.Errorf("expected nil/empty, got %v", items)
	}
}

func TestList_DBError(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("SELECT p.id").
		WithArgs(testOrgID, 0, 0).
		WillReturnError(errors.New("db error"))

	_, _, err := r.List(context.Background(), 0, 0)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// Delete

func TestDelete_Success(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("DELETE FROM prj_projects").
		WithArgs(testOrgID, "my-project").
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := r.Delete(context.Background(), "my-project")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDelete_NotFound(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("DELETE FROM prj_projects").
		WithArgs(testOrgID, "missing").
		WillReturnResult(sqlmock.NewResult(0, 0))

	err := r.Delete(context.Background(), "missing")
	if err == nil {
		t.Fatal("expected error for rows affected = 0")
	}
}

func TestDelete_DBError(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("DELETE FROM prj_projects").
		WithArgs(testOrgID, "x").
		WillReturnError(errors.New("db error"))

	err := r.Delete(context.Background(), "x")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestCountByOrganization(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()
	mock.ExpectQuery("SELECT COUNT").
		WithArgs(testOrgID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(4))
	n, err := r.CountByOrganization(context.Background(), testOrgID)
	if err != nil {
		t.Fatal(err)
	}
	if n != 4 {
		t.Fatalf("n = %d", n)
	}
}
