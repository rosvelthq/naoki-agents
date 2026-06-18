package postgresql_test

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestTouchActivityBatch_EmptyNoOp(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	if err := r.TouchActivityBatch(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestTouchActivityBatch_UpdatesRunningJobs(t *testing.T) {
	r, db, mock := newRepoRegex(t)
	defer db.Close()

	ids := []string{"j-1", "j-2"}
	mock.ExpectExec(`UPDATE orc_jobs`).
		WithArgs(ids[0], ids[1]).
		WillReturnResult(sqlmock.NewResult(0, 2))

	if err := r.TouchActivityBatch(context.Background(), ids); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
