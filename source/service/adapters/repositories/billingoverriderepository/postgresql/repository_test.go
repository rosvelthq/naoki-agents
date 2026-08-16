package postgresql_test

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/billingoverriderepository/postgresql"
	"naokiagents/service/core/domain/billing"
	pg "naokiagents/service/infrastructure/postgresql"
)

func TestListByOrganization(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	mock.ExpectQuery("SELECT key, value FROM bil_entitlement_overrides").
		WithArgs("org-1").
		WillReturnRows(sqlmock.NewRows([]string{"key", "value"}).
			AddRow("projects", []byte("9")))
	got, err := r.ListByOrganization(context.Background(), "org-1")
	if err != nil {
		t.Fatal(err)
	}
	if got[billing.FeatureProjects].Value != 9 {
		t.Fatalf("%+v", got)
	}
}
