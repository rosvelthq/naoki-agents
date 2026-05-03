package postgresql_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	adapter "naokiagents/service/adapters/jobqueue/postgresql"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
	pg "naokiagents/service/infrastructure/postgresql"
)

func jobRow(id string, status string) *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "kind", "status", "payload", "idempotency_key", "lock_key",
		"attempt", "max_attempts", "note", "created_at", "started_at", "completed_at",
	}).AddRow(
		id, "TICKETS_EVALUATION", status, []byte(`{"tickets":["t-1"]}`), "evaluation:t-1", nil,
		0, 3, "", time.Now(), nil, nil,
	)
}

// QueryMatcherEqual requires exact SQL matches — test uses regex matcher
// instead for readability. Use a helper to switch per-test when needed.
func newRepoRegex(t *testing.T) (*adapter.Repository, *sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New() // default: regex
	if err != nil {
		t.Fatal(err)
	}
	return adapter.NewRepository(pg.New(db)), db, mock
}

func TestEnqueue_InsertsFreshRow(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	mock.ExpectQuery(`INSERT INTO jobs`).
		WithArgs("TICKETS_EVALUATION", sqlmock.AnyArg(), "evaluation:t-1", "", 3).
		WillReturnRows(jobRow("j-1", "QUEUED"))

	j := job.Job{
		Kind:           job.KindEvaluation,
		Payload:        []byte(`{"tickets":["t-1"]}`),
		IdempotencyKey: "evaluation:t-1",
		MaxAttempts:    3,
	}
	got, err := r.Enqueue(context.Background(), j)
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	if got.ID != "j-1" || got.Status != job.StatusQueued {
		t.Fatalf("unexpected row: %+v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestEnqueue_PassesLockKeyAndReadsItBack(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	rows := sqlmock.NewRows([]string{
		"id", "kind", "status", "payload", "idempotency_key", "lock_key",
		"attempt", "max_attempts", "note", "created_at", "started_at", "completed_at",
	}).AddRow(
		"j-proj", "TICKETS_EVALUATION", "QUEUED", []byte(`{"tickets":["t-1"]}`), "evaluation:t-1", "project:p-1",
		0, 3, "", time.Now(), nil, nil,
	)
	mock.ExpectQuery(`INSERT INTO jobs`).
		WithArgs("TICKETS_EVALUATION", sqlmock.AnyArg(), "evaluation:t-1", "project:p-1", 3).
		WillReturnRows(rows)

	j := job.Job{
		Kind:           job.KindEvaluation,
		Payload:        []byte(`{"tickets":["t-1"]}`),
		IdempotencyKey: "evaluation:t-1",
		LockKey:        "project:p-1",
		MaxAttempts:    3,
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

func TestClaim_SQLIncludesLockKeyExclusion(t *testing.T) {
	// Smoke test: the Claim SQL must contain the NOT EXISTS subquery
	// that enforces lock_key mutual exclusion. sqlmock can't exercise
	// real Postgres semantics, but it can verify the SQL we emit.
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	mock.ExpectQuery(`lock_key IS NULL OR NOT EXISTS`).
		WithArgs("worker-1").
		WillReturnRows(jobRow("j-1", "RUNNING"))

	if _, err := r.Claim(context.Background(), "worker-1", nil); err != nil {
		t.Fatalf("claim: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestEnqueue_ReturnsExistingOnConflict(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	mock.ExpectQuery(`INSERT INTO jobs`).
		WithArgs("TICKETS_EVALUATION", sqlmock.AnyArg(), "evaluation:t-1", "", 3).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT[\s\S]+FROM jobs[\s\S]+WHERE idempotency_key`).
		WithArgs("evaluation:t-1").
		WillReturnRows(jobRow("j-existing", "QUEUED"))

	j := job.Job{
		Kind:           job.KindEvaluation,
		Payload:        []byte(`{"tickets":["t-1"]}`),
		IdempotencyKey: "evaluation:t-1",
		MaxAttempts:    3,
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

	_, err := r.Enqueue(context.Background(), job.Job{Kind: "BOGUS", IdempotencyKey: "k"})
	if err == nil {
		t.Fatal("expected invalid-kind error")
	}
	_, err = r.Enqueue(context.Background(), job.Job{Kind: job.KindEvaluation})
	if err == nil {
		t.Fatal("expected missing-key error")
	}
}

func TestClaim_NoRowsReturnsErrNoJob(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	mock.ExpectQuery(`UPDATE jobs`).
		WithArgs("worker-1").
		WillReturnError(sql.ErrNoRows)

	_, err := r.Claim(context.Background(), "worker-1", nil)
	if !errors.Is(err, output.ErrNoJob) {
		t.Fatalf("expected ErrNoJob, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestClaim_ReturnsRow(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	mock.ExpectQuery(`UPDATE jobs`).
		WithArgs("worker-1").
		WillReturnRows(jobRow("j-1", "RUNNING"))

	got, err := r.Claim(context.Background(), "worker-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "j-1" || got.Status != job.StatusRunning {
		t.Fatalf("unexpected: %+v", got)
	}
}

func TestComplete_RejectsNonTerminal(t *testing.T) {
	r, db, _ := newRepoRegex(t)
	defer db.Close()

	err := r.Complete(context.Background(), "j-1", job.StatusQueued, "")
	if err == nil {
		t.Fatal("expected error on non-terminal status")
	}
}

func TestComplete_Succeeded(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	mock.ExpectExec(`UPDATE jobs`).
		WithArgs("j-1", "SUCCEEDED", "").
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := r.Complete(context.Background(), "j-1", job.StatusSucceeded, ""); err != nil {
		t.Fatal(err)
	}
}

func TestFail_IssuesUpdate(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	// Fail now does a SELECT kind first (policy lookup), then the UPDATE.
	mock.ExpectQuery(`SELECT kind FROM jobs`).
		WithArgs("j-1").
		WillReturnRows(sqlmock.NewRows([]string{"kind"}).AddRow("TICKETS_EVALUATION"))
	mock.ExpectExec(`UPDATE jobs`).
		WithArgs("j-1", "sandbox crashed", sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := r.Fail(context.Background(), "j-1", "sandbox crashed"); err != nil {
		t.Fatal(err)
	}
}

func TestCancel_IssuesUpdate(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	mock.ExpectExec(`UPDATE jobs`).
		WithArgs("j-1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := r.Cancel(context.Background(), "j-1"); err != nil {
		t.Fatal(err)
	}
}
