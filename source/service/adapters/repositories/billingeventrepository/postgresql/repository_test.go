package postgresql_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/billingeventrepository/postgresql"
	pg "naokiagents/service/infrastructure/postgresql"
)

func TestClaim_Inserts(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	ts := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	mock.ExpectExec("INSERT INTO bil_webhook_events").
		WithArgs("evt_1", "customer.subscription.updated", ts).
		WillReturnResult(sqlmock.NewResult(0, 1))
	ok, err := r.Claim(context.Background(), "evt_1", "customer.subscription.updated", ts)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestClaim_DuplicateIsFalse(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	ts := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	mock.ExpectExec("INSERT INTO bil_webhook_events").
		WithArgs("evt_1", "customer.subscription.updated", ts).
		WillReturnError(errors.New("ERROR: duplicate key value violates unique constraint (SQLSTATE 23505)"))
	ok, err := r.Claim(context.Background(), "evt_1", "customer.subscription.updated", ts)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("duplicate claim should return false")
	}
}
