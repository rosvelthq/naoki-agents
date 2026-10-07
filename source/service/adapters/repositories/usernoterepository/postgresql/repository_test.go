package postgresql_test

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/usernoterepository/postgresql"
	"naokiagents/service/core/domain/memory"
	pg "naokiagents/service/infrastructure/postgresql"
)

func TestEveryMethodBindsTheAccount(t *testing.T) {
	ctx := context.Background()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))

	mock.ExpectQuery("WHERE account_id = \\$1").WithArgs("acc").WillReturnRows(sqlmock.NewRows([]string{"id", "account_id", "key", "body", "origin", "created_at", "updated_at"}))
	mock.ExpectExec("INSERT INTO mem_usr_memories").WithArgs("acc", "language", "es", "USER").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("INSERT INTO mem_usr_memories").WithArgs("acc", "hi", "AGENT", memory.FreeUserNotesMax).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("n"))
	mock.ExpectExec("WHERE account_id = \\$1 AND id = \\$2").WithArgs("acc", "n").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("WHERE account_id = \\$1 AND key = \\$2").WithArgs("acc", "address").WillReturnResult(sqlmock.NewResult(0, 1))

	if _, err := r.List(ctx, "acc"); err != nil {
		t.Fatal(err)
	}
	if err := r.UpsertProfile(ctx, "acc", memory.KeyLanguage, "es", memory.UserOriginUser); err != nil {
		t.Fatal(err)
	}
	if _, err := r.AddNote(ctx, "acc", "hi", memory.UserOriginAgent); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteNote(ctx, "acc", "n"); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteProfile(ctx, "acc", memory.KeyAddress); err != nil {
		t.Fatal(err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestUpsertProfileRejectsValuesTheKeyDoesNotAccept(t *testing.T) {
	db, _, _ := sqlmock.New()
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	if err := r.UpsertProfile(context.Background(), "acc", memory.KeyDetails, "EVERYTHING", memory.UserOriginUser); err == nil {
		t.Fatal("expected an error")
	}
}

func TestAddNoteReportsTheCapWhenNoRowIsInserted(t *testing.T) {
	db, mock, _ := sqlmock.New()
	defer db.Close()
	mock.ExpectQuery("INSERT INTO mem_usr_memories").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	r := repo.NewRepository(pg.New(db))
	if _, err := r.AddNote(context.Background(), "acc", "one more", memory.UserOriginUser); err != memory.ErrLimitReached {
		t.Fatalf("err = %v", err)
	}
}
