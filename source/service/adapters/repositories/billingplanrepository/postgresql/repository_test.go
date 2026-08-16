package postgresql_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/billingplanrepository/postgresql"
	"naokiagents/service/core/domain/billing"
	pg "naokiagents/service/infrastructure/postgresql"
)

const limitsJSON = `{"seats":1,"projects":1,"repositories":1,"tickets":50,"threads_per_ticket":3,"mcp_servers":2}`

func setup(t *testing.T) (*repo.Repository, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	return repo.NewRepository(pg.New(db)), mock, func() { db.Close() }
}

func planColumns() []string {
	return []string{
		"id", "code", "interval", "billing_mode", "name", "description",
		"product_rid", "price_rid", "unit_amount_cents", "currency", "limits",
		"is_public", "active", "sort",
	}
}

func TestListPublicActive(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()
	mock.ExpectQuery("SELECT .+ FROM bil_plans").
		WillReturnRows(sqlmock.NewRows(planColumns()).AddRow(
			"p-1", "free", "month", "flat", "Free", "", nil, nil, 0, "usd",
			[]byte(limitsJSON), true, true, 10,
		))
	plans, err := r.ListPublicActive(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 1 || plans[0].Code != "free" || plans[0].Limits.Seats.Value != 1 {
		t.Fatalf("%+v", plans)
	}
}

func TestGetByCodeAndInterval_NotFound(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()
	mock.ExpectQuery("SELECT .+ FROM bil_plans").
		WithArgs("missing", "month").
		WillReturnError(sql.ErrNoRows)
	got, err := r.GetByCodeAndInterval(context.Background(), "missing", billing.IntervalMonth)
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("got %+v", got)
	}
}
