package postgresql_test

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/threadrepository/postgresql"
	pg "naokiagents/service/infrastructure/postgresql"
)

func TestCountNonSystemByTicket(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	mock.ExpectQuery("SELECT COUNT").
		WithArgs("org-1", "tkt-1").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	n, err := r.CountNonSystemByTicket(context.Background(), "org-1", "tkt-1")
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("n = %d", n)
	}
}
