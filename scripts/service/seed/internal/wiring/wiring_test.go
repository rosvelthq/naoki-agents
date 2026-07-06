package wiring

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestEnsureOrganizationBucket_Idempotent(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectExec(`INSERT INTO stg_buckets`).
		WithArgs("org-1", "org_org-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO stg_buckets`).
		WithArgs("org-1", "org_org-1").
		WillReturnResult(sqlmock.NewResult(0, 0))

	if err := EnsureOrganizationBucket(context.Background(), db, "org-1"); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if err := EnsureOrganizationBucket(context.Background(), db, "org-1"); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet expectations: %v", err)
	}
}
