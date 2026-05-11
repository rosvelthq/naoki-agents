package postgresql_test

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/accountrepository/postgresql"
	"naokiagents/service/core/domain/auth"
	pg "naokiagents/service/infrastructure/postgresql"
)

func TestCreate_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db))

	mock.ExpectExec("INSERT INTO idn_accounts").
		WithArgs("a-1", "a-1", "alice").
		WillReturnResult(sqlmock.NewResult(0, 1))

	err = r.Create(context.Background(), auth.Account{ID: "a-1", Name: "alice"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestCreate_DuplicateID(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewRepository(pg.New(db))

	mock.ExpectExec("INSERT INTO idn_accounts").
		WithArgs("a-1", "a-1", "alice").
		WillReturnError(errors.New("unique_violation"))

	err = r.Create(context.Background(), auth.Account{ID: "a-1", Name: "alice"})
	if err == nil {
		t.Fatal("expected error, got nil")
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

	mock.ExpectExec("INSERT INTO idn_accounts").
		WithArgs("a-1", "a-1", "alice").
		WillReturnError(errors.New("connection refused"))

	err = r.Create(context.Background(), auth.Account{ID: "a-1", Name: "alice"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
