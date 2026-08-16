package postgresql_test

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/vcsrepositorylinkrepository/postgresql"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	pg "naokiagents/service/infrastructure/postgresql"
)

func TestCountByOrganization(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db), currentorganization.New("org-1"))
	mock.ExpectQuery("SELECT COUNT").
		WithArgs("org-1").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))
	n, err := r.CountByOrganization(context.Background(), "org-1")
	if err != nil {
		t.Fatal(err)
	}
	if n != 5 {
		t.Fatalf("n = %d", n)
	}
}
