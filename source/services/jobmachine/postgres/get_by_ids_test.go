package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestGetByIDs_EmptySlice(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	m, err := r.GetByIDs(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(m) != 0 {
		t.Fatalf("expected empty map, got %d", len(m))
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestGetByIDs_ReturnsMatchingJobs(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	ids := []string{"j-1", "j-2"}
	rows := sqlmock.NewRows([]string{
		"id", "organization_id", "idempotency", "kind", "status", "payload", "result", "priority",
		"lock_key", "attempt", "max_attempts",
		"claimable_at", "expires_at", "created_at", "last_activity_at", "lease_id", "keys",
	}).AddRow(
		"j-1", nil, "k-1", "TICKETS_EVALUATION", "RUNNING", []byte(`{}`), []byte(`{}`), 0,
		nil, 1, 3, time.Now(), nil, time.Now(), time.Now(), nil, "{}",
	).AddRow(
		"j-2", nil, "k-2", "TICKETS_EXECUTION", "QUEUED", []byte(`{}`), []byte(`{}`), 0,
		nil, 1, 3, time.Now(), nil, time.Now(), nil, nil, "{}",
	)
	mock.ExpectQuery(`SELECT .+ FROM orc_jobs WHERE id IN`).
		WithArgs(ids[0], ids[1]).
		WillReturnRows(rows)

	m, err := r.GetByIDs(context.Background(), ids)
	if err != nil {
		t.Fatal(err)
	}
	if len(m) != 2 {
		t.Fatalf("expected 2 jobs, got %d", len(m))
	}
	if m["j-1"] == nil || m["j-2"] == nil {
		t.Fatal("missing expected job keys")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
