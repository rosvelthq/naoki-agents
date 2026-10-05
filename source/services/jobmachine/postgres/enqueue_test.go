package postgres_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"naokiagents/services/jobmachine"
	"naokiagents/services/jobmachine/postgres"
)

const kindEvaluation jobmachine.Kind = "TICKETS_EVALUATION"

func jobRow(id string, status string) *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "organization_id", "idempotency", "kind", "status", "payload", "result", "priority",
		"lock_key", "attempt", "max_attempts",
		"claimable_at", "expires_at", "created_at", "last_activity_at", "lease_id", "keys",
	}).AddRow(
		id, nil, "evaluation:t-1", "TICKETS_EVALUATION", status, []byte(`{"tickets":["t-1"]}`), []byte(`{}`), 0,
		nil, 1, 3, time.Now(), nil, time.Now(), nil, nil, "{}",
	)
}

func newRepoRegex(t *testing.T) (*postgres.Queue, *sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	return postgres.New(db), db, mock
}

func TestEnqueue_InsertsFreshRow(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	now := time.Now()
	mock.ExpectQuery(`INSERT INTO orc_jobs`).
		WithArgs(nil, "evaluation:t-1", "TICKETS_EVALUATION", sqlmock.AnyArg(), "", 0, 3, now, nil, "{}").
		WillReturnRows(jobRow("j-1", "QUEUED"))

	j := jobmachine.Job{
		Kind:        kindEvaluation,
		Payload:     []byte(`{"tickets":["t-1"]}`),
		Idempotency: "evaluation:t-1",
		MaxAttempts: 3,
		ClaimableAt: now,
	}
	got, err := r.Enqueue(context.Background(), j)
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if got.ID != "j-1" || got.Status != jobmachine.StatusQueued {
		t.Fatalf("unexpected row: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestEnqueue_PassesLockKeyAndReadsItBack(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	now := time.Now()
	rows := sqlmock.NewRows([]string{
		"id", "organization_id", "idempotency", "kind", "status", "payload", "result", "priority",
		"lock_key", "attempt", "max_attempts",
		"claimable_at", "expires_at", "created_at", "last_activity_at", "lease_id", "keys",
	}).AddRow(
		"j-proj", nil, "evaluation:t-1", "TICKETS_EVALUATION", "QUEUED", []byte(`{"tickets":["t-1"]}`), []byte(`{}`), 0,
		"project:p-1", 1, 3, time.Now(), nil, time.Now(), nil, nil, "{}",
	)
	mock.ExpectQuery(`INSERT INTO orc_jobs`).
		WithArgs(nil, "evaluation:t-1", "TICKETS_EVALUATION", sqlmock.AnyArg(), "project:p-1", 0, 3, now, nil, "{}").
		WillReturnRows(rows)

	j := jobmachine.Job{
		Kind:        kindEvaluation,
		Payload:     []byte(`{"tickets":["t-1"]}`),
		Idempotency: "evaluation:t-1",
		LockKey:     "project:p-1",
		MaxAttempts: 3,
		ClaimableAt: now,
	}
	got, err := r.Enqueue(context.Background(), j)
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if got.LockKey != "project:p-1" {
		t.Errorf("LockKey round-trip failed: got %q", got.LockKey)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestEnqueue_PersistsKeysAndReadsThemBack(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	now := time.Now()
	rows := sqlmock.NewRows([]string{
		"id", "organization_id", "idempotency", "kind", "status", "payload", "result", "priority",
		"lock_key", "attempt", "max_attempts",
		"claimable_at", "expires_at", "created_at", "last_activity_at", "lease_id", "keys",
	}).AddRow(
		"j-keys", nil, "evaluation:t-1", "TICKETS_EVALUATION", "QUEUED", []byte(`{}`), []byte(`{}`), 0,
		nil, 1, 3, now, nil, now, nil, nil, `{"ticket:t-1","project:p-1"}`,
	)
	mock.ExpectQuery(`INSERT INTO orc_jobs`).
		WithArgs(nil, "evaluation:t-1", "TICKETS_EVALUATION", sqlmock.AnyArg(), "", 0, 3, now, nil, `{"ticket:t-1","project:p-1"}`).
		WillReturnRows(rows)

	got, err := r.Enqueue(context.Background(), jobmachine.Job{
		Kind:        kindEvaluation,
		Idempotency: "evaluation:t-1",
		MaxAttempts: 3,
		ClaimableAt: now,
		Keys:        []string{"ticket:t-1", "project:p-1"},
	})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if len(got.Keys) != 2 || got.Keys[0] != "ticket:t-1" || got.Keys[1] != "project:p-1" {
		t.Errorf("keys round-trip failed: got %v", got.Keys)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestEnqueue_ReturnsExistingOnConflict(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	now := time.Now()
	mock.ExpectQuery(`INSERT INTO orc_jobs`).
		WithArgs(nil, "evaluation:t-1", "TICKETS_EVALUATION", sqlmock.AnyArg(), "", 0, 3, now, nil, "{}").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT[\s\S]+FROM orc_jobs[\s\S]+WHERE idempotency`).
		WithArgs("evaluation:t-1").
		WillReturnRows(jobRow("j-existing", "QUEUED"))

	j := jobmachine.Job{
		Kind:        kindEvaluation,
		Payload:     []byte(`{"tickets":["t-1"]}`),
		Idempotency: "evaluation:t-1",
		MaxAttempts: 3,
		ClaimableAt: now,
	}
	got, err := r.Enqueue(context.Background(), j)
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if got.ID != "j-existing" {
		t.Fatalf("expected existing id, got %q", got.ID)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestEnqueue_RejectsInvalid(t *testing.T) {
	r, db, _ := newRepoRegex(t)
	defer db.Close()

	_, err := r.Enqueue(context.Background(), jobmachine.Job{Kind: "BOGUS"})
	if err == nil {
		t.Fatal("expected missing-idempotency error")
	}
	_, err = r.Enqueue(context.Background(), jobmachine.Job{Kind: kindEvaluation})
	if err == nil {
		t.Fatal("expected missing-idempotency error")
	}
}
