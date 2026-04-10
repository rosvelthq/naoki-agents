package postgresql_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/organizationrepository/postgresql"
	"naokiagents/service/core/domain/organization"
	pg "naokiagents/service/infrastructure/postgresql"
)

// ---------------------------------------------------------------------------
// Create
// ---------------------------------------------------------------------------

func TestCreate_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db))

	mock.ExpectQuery("INSERT INTO organizations").
		WithArgs("Personal", "a-1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("org-1"))

	id, err := r.Create(context.Background(), organization.Organization{
		Name: "Personal", AdministratorAccount: "a-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != "org-1" {
		t.Errorf("id = %q, want %q", id, "org-1")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestCreate_DBError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db))

	mock.ExpectQuery("INSERT INTO organizations").
		WithArgs("Personal", "a-1").
		WillReturnError(errors.New("db error"))

	_, err = r.Create(context.Background(), organization.Organization{
		Name: "Personal", AdministratorAccount: "a-1",
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// GetByAccountID
// ---------------------------------------------------------------------------

func TestGetByAccountID_Found(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db))

	mock.ExpectQuery("SELECT o.id, o.name, o.administrator_account_id").
		WithArgs("a-1").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "administrator_account_id"}).
			AddRow("org-1", "Personal", "a-1"))

	org, err := r.GetByAccountID(context.Background(), "a-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if org == nil {
		t.Fatal("expected org, got nil")
	}
	if org.ID != "org-1" {
		t.Errorf("ID = %q, want %q", org.ID, "org-1")
	}
	if org.Name != "Personal" {
		t.Errorf("Name = %q, want %q", org.Name, "Personal")
	}
}

func TestGetByAccountID_NotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db))

	mock.ExpectQuery("SELECT o.id, o.name, o.administrator_account_id").
		WithArgs("a-999").
		WillReturnError(sql.ErrNoRows)

	org, err := r.GetByAccountID(context.Background(), "a-999")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if org != nil {
		t.Errorf("expected nil org, got %v", org)
	}
}

func TestGetByAccountID_DBError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db))

	mock.ExpectQuery("SELECT o.id, o.name, o.administrator_account_id").
		WithArgs("a-1").
		WillReturnError(errors.New("connection lost"))

	_, err = r.GetByAccountID(context.Background(), "a-1")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---------------------------------------------------------------------------
// AddMember
// ---------------------------------------------------------------------------

func TestAddMember_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db))

	mock.ExpectExec("INSERT INTO account_organizations").
		WithArgs("a-1", "org-1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	err = r.AddMember(context.Background(), "a-1", "org-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestAddMember_Duplicate(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db))

	mock.ExpectExec("INSERT INTO account_organizations").
		WithArgs("a-1", "org-1").
		WillReturnError(errors.New("unique_violation"))

	err = r.AddMember(context.Background(), "a-1", "org-1")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestAddMember_DBError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db))

	mock.ExpectExec("INSERT INTO account_organizations").
		WithArgs("a-1", "org-1").
		WillReturnError(errors.New("db error"))

	err = r.AddMember(context.Background(), "a-1", "org-1")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
