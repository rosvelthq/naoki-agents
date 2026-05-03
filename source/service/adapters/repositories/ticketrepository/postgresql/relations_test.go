package postgresql_test

import (
	"context"
	"database/sql/driver"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/ticketrepository/postgresql"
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

func TestLinkChildren_InsertsCHILD_OF(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec(`INSERT INTO ticket_relations.+SELECT.+CHILD_OF.+unnest`).
		WithArgs("p-1", anyArg{}).
		WillReturnResult(sqlmock.NewResult(0, 2))

	if err := r.LinkChildren(context.Background(), "p-1", []string{"c-1", "c-2"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestLinkChildren_EmptyIsNoop(t *testing.T) {
	r, _, cleanup := setup(t)
	defer cleanup()

	if err := r.LinkChildren(context.Background(), "p-1", nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLinkChildren_DBError(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("INSERT INTO ticket_relations").
		WillReturnError(errors.New("db error"))

	if err := r.LinkChildren(context.Background(), "p-1", []string{"c-1"}); err == nil {
		t.Fatal("expected error, got nil")
	}
}

type anyArg struct{}

func (anyArg) Match(driver.Value) bool { return true }
