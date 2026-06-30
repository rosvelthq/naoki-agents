package postgresql_test

import (
	"context"
	"database/sql"
	"encoding/json"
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
		"id", "organization_id", "idempotency", "kind", "status", "payload", "result", "priority",
		"lock_key", "attempt", "max_attempts",
		"claimable_at", "expires_at", "created_at", "last_activity_at",
	}).AddRow(
		id, nil, "evaluation:t-1", "TICKETS_EVALUATION", status, []byte(`{"tickets":["t-1"]}`), []byte(`{}`), 0,
		nil, 1, 3, time.Now(), nil, time.Now(), nil,
	)
}

func jobLogRow(jobID string, status string) *sqlmock.Rows {
	return sqlmock.NewRows([]string{
		"id", "job_id", "organization_id", "status", "note", "locked_by", "locked_key",
		"attempt", "started_at", "finished_at",
	}).AddRow(
		"log-1", jobID, nil, status, "", "worker-1", "", 1, time.Now(), nil,
	)
}

func newRepoRegex(t *testing.T) (*adapter.Repository, *sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	return adapter.NewRepository(pg.New(db)), db, mock
}

func TestEnqueue_InsertsFreshRow(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	now := time.Now()
	mock.ExpectQuery(`INSERT INTO orc_jobs`).
		WithArgs(nil, "evaluation:t-1", "TICKETS_EVALUATION", sqlmock.AnyArg(), "", 0, 3, now, nil).
		WillReturnRows(jobRow("j-1", "QUEUED"))

	j := job.Job{
		Kind:        job.KindEvaluation,
		Payload:     []byte(`{"tickets":["t-1"]}`),
		Idempotency: "evaluation:t-1",
		MaxAttempts: 3,
		ClaimableAt: now,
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

	now := time.Now()
	rows := sqlmock.NewRows([]string{
		"id", "organization_id", "idempotency", "kind", "status", "payload", "result", "priority",
		"lock_key", "attempt", "max_attempts",
		"claimable_at", "expires_at", "created_at", "last_activity_at",
	}).AddRow(
		"j-proj", nil, "evaluation:t-1", "TICKETS_EVALUATION", "QUEUED", []byte(`{"tickets":["t-1"]}`), []byte(`{}`), 0,
		"project:p-1", 1, 3, time.Now(), nil, time.Now(), nil,
	)
	mock.ExpectQuery(`INSERT INTO orc_jobs`).
		WithArgs(nil, "evaluation:t-1", "TICKETS_EVALUATION", sqlmock.AnyArg(), "project:p-1", 0, 3, now, nil).
		WillReturnRows(rows)

	j := job.Job{
		Kind:        job.KindEvaluation,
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

func TestClaim_SQLIncludesLockKeyExclusion(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	mock.ExpectQuery(`lock_key IS NULL OR NOT EXISTS`).
		WithArgs().
		WillReturnRows(jobRow("j-1", "RUNNING"))
	mock.ExpectQuery(`INSERT INTO orc_job_logs`).
		WithArgs("j-1", nil, "worker-1", "", 1).
		WillReturnRows(jobLogRow("j-1", "RUNNING"))

	_, _, err := r.Claim(context.Background(), "worker-1", nil)
	if err != nil {
		t.Fatalf("claim: %v", err)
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
		WithArgs(nil, "evaluation:t-1", "TICKETS_EVALUATION", sqlmock.AnyArg(), "", 0, 3, now, nil).
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT[\s\S]+FROM orc_jobs[\s\S]+WHERE idempotency`).
		WithArgs("evaluation:t-1").
		WillReturnRows(jobRow("j-existing", "QUEUED"))

	j := job.Job{
		Kind:        job.KindEvaluation,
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

	_, err := r.Enqueue(context.Background(), job.Job{Kind: "BOGUS"})
	if err == nil {
		t.Fatal("expected missing-idempotency error")
	}
	_, err = r.Enqueue(context.Background(), job.Job{Kind: job.KindEvaluation})
	if err == nil {
		t.Fatal("expected missing-idempotency error")
	}
}

func TestClaim_NoRowsReturnsErrNoJob(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	mock.ExpectQuery(`UPDATE orc_jobs`).
		WithArgs().
		WillReturnError(sql.ErrNoRows)

	_, _, err := r.Claim(context.Background(), "worker-1", nil)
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

	mock.ExpectQuery(`UPDATE orc_jobs`).
		WithArgs().
		WillReturnRows(jobRow("j-1", "RUNNING"))
	mock.ExpectQuery(`INSERT INTO orc_job_logs`).
		WithArgs("j-1", nil, "worker-1", "", 1).
		WillReturnRows(jobLogRow("j-1", "RUNNING"))

	got, logEntry, err := r.Claim(context.Background(), "worker-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "j-1" || got.Status != job.StatusRunning {
		t.Fatalf("unexpected: %+v", got)
	}
	if logEntry.Status != job.LogStatusRunning {
		t.Fatalf("unexpected log status: %s", logEntry.Status)
	}
}

func TestComplete_Succeeded(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	mock.ExpectExec(`UPDATE orc_jobs`).
		WithArgs("j-1", json.RawMessage("{}")).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE orc_job_logs`).
		WithArgs("j-1", "SUCCEEDED", "").
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := r.Complete(context.Background(), "j-1", job.LogStatusSucceeded, "", nil); err != nil {
		t.Fatal(err)
	}
}

func TestFail_IssuesUpdate(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	claimableAt := time.Now().Add(5 * time.Minute)

	mock.ExpectExec(`UPDATE orc_jobs`).
		WithArgs("j-1", claimableAt).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE orc_job_logs`).
		WithArgs("j-1", "sandbox crashed").
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := r.Fail(context.Background(), "j-1", "sandbox crashed", claimableAt); err != nil {
		t.Fatal(err)
	}
}

func TestCancel_IssuesUpdate(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	mock.ExpectExec(`UPDATE orc_jobs`).
		WithArgs("j-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE orc_job_logs`).
		WithArgs("j-1").
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := r.Cancel(context.Background(), "j-1"); err != nil {
		t.Fatal(err)
	}
}
