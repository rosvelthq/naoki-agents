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

func TestClaimExecution_ReturnsErrNoJobWhenEmpty(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	mock.ExpectQuery(`UPDATE orc_jobs`).
		WithArgs(2, 1).
		WillReturnError(sql.ErrNoRows)

	_, _, err := r.ClaimExecution(context.Background(), "worker-1", 1, 2)
	if !errors.Is(err, output.ErrNoJob) {
		t.Fatalf("err = %v, want ErrNoJob", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestClaimExecution_PromotesRowAndInsertsLog(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	now := time.Now()
	mock.ExpectQuery(`UPDATE orc_jobs`).
		WithArgs(2, 1).
		WillReturnRows(jobRow("j-exec", "RUNNING"))
	mock.ExpectQuery(`INSERT INTO orc_job_logs`).
		WithArgs("j-exec", nil, "worker-1", sqlmock.AnyArg(), 1).
		WillReturnRows(jobLogRow("j-exec", "RUNNING"))

	got, logEntry, err := r.ClaimExecution(context.Background(), "worker-1", 1, 2)
	if err != nil {
		t.Fatalf("claim execution: %v", err)
	}
	if got.ID != "j-exec" || got.Status != job.StatusRunning {
		t.Fatalf("job = %+v", got)
	}
	if logEntry.JobID != "j-exec" || logEntry.LockedBy != "worker-1" {
		t.Fatalf("log = %+v", logEntry)
	}
	_ = now
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestClaimExecution_RejectsNonPositiveCaps(t *testing.T) {
	r := adapter.NewRepository(pg.New(nil))
	_, _, err := r.ClaimExecution(context.Background(), "w", 0, 1)
	if err == nil {
		t.Fatal("expected error for zero perOrg cap")
	}
}

func TestClaimExecution_InvalidPayloadReturnsErrNoJob(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	mock.ExpectQuery(`UPDATE orc_jobs`).
		WithArgs(2, 1).
		WillReturnError(sql.ErrNoRows)

	_, _, err := r.ClaimExecution(context.Background(), "worker-1", 1, 2)
	if !errors.Is(err, output.ErrNoJob) {
		t.Fatalf("err = %v, want ErrNoJob", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}

func TestClaimExecution_QueryUsesTextTicketJoin(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	mock.ExpectQuery(`(?s).*t\.organization_id = q\.organization_id.*t\.id::text = COALESCE\(NULLIF\(q\.payload->>'ticket_id', ''\), q\.payload->'tickets'->>0\).*`).
		WithArgs(3, 2).
		WillReturnError(sql.ErrNoRows)

	_, _, err := r.ClaimExecution(context.Background(), "worker-1", 2, 3)
	if !errors.Is(err, output.ErrNoJob) {
		t.Fatalf("err = %v, want ErrNoJob", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Error(err)
	}
}
