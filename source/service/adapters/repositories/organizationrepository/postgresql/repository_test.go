package postgresql_test

import (
	"context"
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

func TestListByAccount_Success(t *testing.T) {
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

	items, err := r.ListByAccount(context.Background(), "a-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 1 || items[0].ID != "org-1" || items[0].Name != "Personal" {
		t.Fatalf("items = %#v", items)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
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
