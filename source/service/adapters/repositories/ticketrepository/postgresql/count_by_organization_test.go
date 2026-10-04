package postgresql_test

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/ticketrepository/postgresql"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	pg "naokiagents/service/infrastructure/postgresql"
)

func TestCountByOrganization(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db), currentorganization.New(testOrgID), &fakeConversations{})
	mock.ExpectQuery("SELECT COUNT").
		WithArgs(testOrgID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(7))
	n, err := r.CountByOrganization(context.Background(), testOrgID)
	if err != nil {
		t.Fatal(err)
	}
	if n != 7 {
		t.Fatalf("n = %d", n)
	}
}
