package postgres_test

import (
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"naokiagents/service/adapters/logging/postgres"
	domainlog "naokiagents/service/core/domain/log"
)

func TestAdapter_EndToEndSqlmock(t *testing.T) {
	t.Parallel()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectExec(`CREATE TABLE IF NOT EXISTS`).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`CREATE INDEX IF NOT EXISTS`).
		WillReturnResult(sqlmock.NewResult(0, 0))

	mock.ExpectExec(`INSERT INTO "__logs"`).
		WithArgs("naoki/service", "dev", sqlmock.AnyArg(), "INFO", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	a := postgres.New(db, postgres.Options{})
	a.Log(domainlog.NewInfo("hello", domainlog.Fields("job_id", "j1", "context", "job", "phase", "claim")))

	time.Sleep(50 * time.Millisecond)

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAdapter_InvalidTableFallsBackToDefault(t *testing.T) {
	t.Parallel()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherRegexp))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectExec(`CREATE TABLE IF NOT EXISTS "__logs"`).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`CREATE INDEX IF NOT EXISTS`).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`INSERT INTO "__logs"`).
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), "INFO", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	postgres.New(db, postgres.Options{Table: `bad:name`}).Log(domainlog.NewInfo("x"))
	time.Sleep(50 * time.Millisecond)

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
