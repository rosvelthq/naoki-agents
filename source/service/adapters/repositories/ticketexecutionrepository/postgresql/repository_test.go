package postgresql_test

import (
	"context"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/ticketexecutionrepository/postgresql"
	"naokiagents/service/core/domain/ticketexecution"
	pg "naokiagents/service/infrastructure/postgresql"
)

func setup(t *testing.T) (*repo.Repository, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	return repo.NewRepository(pg.New(db)), mock, func() { db.Close() }
}

func TestCreate_DefaultsRunningWhenStatusEmpty(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("INSERT INTO ticket_executions").
		WithArgs(
			"t-1", "job-1", string(ticketexecution.StatusRunning),
			0, 0, 0.0, anyArg{},
			anyArg{}, anyArg{},
		).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("e-1"))

	id, err := r.Create(context.Background(), ticketexecution.Attempt{
		TicketID: "t-1",
		JobID:    "job-1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != "e-1" {
		t.Errorf("id = %q, want e-1", id)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestCreate_DBError(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("INSERT INTO ticket_executions").
		WillReturnError(errors.New("db error"))

	if _, err := r.Create(context.Background(), ticketexecution.Attempt{
		TicketID: "t-1", JobID: "job-1",
	}); err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestUpdate_Success(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	completed := time.Now().UTC()
	mock.ExpectExec("UPDATE ticket_executions").
		WithArgs(
			"e-1", string(ticketexecution.StatusSucceeded),
			7, 12345, 0.123, anyArg{},
			anyArg{},
		).
		WillReturnResult(sqlmock.NewResult(0, 1))

	err := r.Update(context.Background(), ticketexecution.Attempt{
		ID:             "e-1",
		Status:         ticketexecution.StatusSucceeded,
		IterationCount: 7,
		TokensUsed:     12345,
		CostUSD:        0.123,
		StoppedReason:  ticketexecution.StoppedReasonDone,
		CompletedAt:    &completed,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestUpdate_NotFound(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("UPDATE ticket_executions").
		WillReturnResult(sqlmock.NewResult(0, 0))

	err := r.Update(context.Background(), ticketexecution.Attempt{
		ID:     "e-missing",
		Status: ticketexecution.StatusFailed,
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestGetLatestForTicket_Success(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	started := time.Now().UTC()
	completed := started.Add(time.Minute)
	mock.ExpectQuery("SELECT (.+) FROM ticket_executions").
		WithArgs("t-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "ticket_id", "job_id", "status",
			"iteration_count", "tokens_used", "cost_usd", "stopped_reason",
			"started_at", "completed_at",
		}).AddRow(
			"e-9", "t-1", "job-1", "SUCCEEDED",
			7, 12345, 0.123, "DONE",
			started, completed,
		))

	got, err := r.GetLatestForTicket(context.Background(), "t-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got == nil {
		t.Fatal("expected attempt, got nil")
	}
	if got.ID != "e-9" || got.Status != ticketexecution.StatusSucceeded {
		t.Errorf("unexpected attempt: %+v", got)
	}
	if got.StoppedReason != ticketexecution.StoppedReasonDone {
		t.Errorf("StoppedReason = %q", got.StoppedReason)
	}
	if got.CompletedAt == nil {
		t.Error("CompletedAt = nil, want set")
	}
}

func TestGetLatestForTicket_NotFound(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("SELECT (.+) FROM ticket_executions").
		WithArgs("t-missing").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "ticket_id", "job_id", "status",
			"iteration_count", "tokens_used", "cost_usd", "stopped_reason",
			"started_at", "completed_at",
		}))

	got, err := r.GetLatestForTicket(context.Background(), "t-missing")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != nil {
		t.Errorf("expected nil, got %+v", got)
	}
}

func TestInsertWorkspaceOutcome_Success(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("INSERT INTO ticket_execution_workspaces").
		WithArgs(
			"e-1", "repo-1", "naoki/exec/t-1/1",
			"deadbeef", "cafebabe", anyArg{}, "diff",
		).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("ow-1"))

	id, err := r.InsertWorkspaceOutcome(context.Background(), ticketexecution.WorkspaceOutcome{
		AttemptID:    "e-1",
		RepositoryID: "repo-1",
		BranchName:   "naoki/exec/t-1/1",
		BaseSHA:      "deadbeef",
		HeadSHA:      "cafebabe",
		Diff:         "diff",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != "ow-1" {
		t.Errorf("id = %q, want ow-1", id)
	}
}

func TestUpdateWorkspaceOutcomePR_Success(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectExec("UPDATE ticket_execution_workspaces").
		WithArgs("ow-1", 42).
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := r.UpdateWorkspaceOutcomePR(context.Background(), "ow-1", 42); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestListWorkspaceOutcomes_Zero(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("SELECT (.+) FROM ticket_execution_workspaces").
		WithArgs("e-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "ticket_execution_id", "repository_id",
			"branch_name", "base_sha", "head_sha",
			"pr_number", "diff", "created_at",
		}))

	got, err := r.ListWorkspaceOutcomes(context.Background(), "e-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("expected 0 outcomes, got %d", len(got))
	}
}

func TestListWorkspaceOutcomes_One(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	created := time.Now().UTC()
	mock.ExpectQuery("SELECT (.+) FROM ticket_execution_workspaces").
		WithArgs("e-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "ticket_execution_id", "repository_id",
			"branch_name", "base_sha", "head_sha",
			"pr_number", "diff", "created_at",
		}).AddRow(
			"ow-1", "e-1", "repo-1",
			"naoki/exec/t-1/1", "deadbeef", "cafebabe",
			nil, "diff text", created,
		))

	got, err := r.ListWorkspaceOutcomes(context.Background(), "e-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 outcome, got %d", len(got))
	}
	o := got[0]
	if o.ID != "ow-1" || o.AttemptID != "e-1" || o.RepositoryID != "repo-1" {
		t.Errorf("outcome IDs wrong: %+v", o)
	}
	if o.BranchName != "naoki/exec/t-1/1" || o.BaseSHA != "deadbeef" || o.HeadSHA != "cafebabe" {
		t.Errorf("outcome SHAs wrong: %+v", o)
	}
	if o.PRNumber != nil {
		t.Errorf("PRNumber should be nil, got %v", o.PRNumber)
	}
	if o.Diff != "diff text" {
		t.Errorf("diff = %q, want %q", o.Diff, "diff text")
	}
}

func TestListWorkspaceOutcomes_Two(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	created := time.Now().UTC()
	mock.ExpectQuery("SELECT (.+) FROM ticket_execution_workspaces").
		WithArgs("e-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "ticket_execution_id", "repository_id",
			"branch_name", "base_sha", "head_sha",
			"pr_number", "diff", "created_at",
		}).
			AddRow("ow-1", "e-1", "repo-1", "branch-a", "sha-a", "sha-b", nil, "", created).
			AddRow("ow-2", "e-1", "repo-2", "branch-b", "sha-c", "sha-c", int64(5), "d", created),
		)

	got, err := r.ListWorkspaceOutcomes(context.Background(), "e-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 outcomes, got %d", len(got))
	}
	if got[0].ID != "ow-1" || got[0].PRNumber != nil {
		t.Errorf("first outcome wrong: %+v", got[0])
	}
	if got[1].ID != "ow-2" || got[1].PRNumber == nil || *got[1].PRNumber != 5 {
		t.Errorf("second outcome wrong: %+v", got[1])
	}
	if got[1].HasDelta() {
		t.Errorf("second outcome: HeadSHA==BaseSHA but HasDelta() = true")
	}
	if !got[0].HasDelta() {
		t.Errorf("first outcome: HeadSHA!=BaseSHA but HasDelta() = false")
	}
}

// anyArg matches any driver value — used where the exact wire encoding
// (sql.NullString vs nil) is implementation detail of the driver.
type anyArg struct{}

func (anyArg) Match(driver.Value) bool { return true }
