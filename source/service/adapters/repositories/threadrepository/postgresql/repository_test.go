package postgresql_test

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/threadrepository/postgresql"
	pg "naokiagents/service/infrastructure/postgresql"
)

func TestCountNonSystemByTicket(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	mock.ExpectQuery("SELECT COUNT").
		WithArgs("org-1", "tkt-1").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	n, err := r.CountNonSystemByTicket(context.Background(), "org-1", "tkt-1")
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("n = %d", n)
	}
}

func TestLastActivityByTickets(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := repo.NewRepository(pg.New(db))
	at := time.Date(2026, 10, 6, 10, 0, 0, 0, time.UTC)
	mock.ExpectQuery(`SELECT l.ticket_id::text, max\(last.published_at\)`).
		WithArgs("org-1", "{t-1,t-2}").
		WillReturnRows(sqlmock.NewRows([]string{"ticket_id", "max"}).AddRow("t-1", at))
	got, err := r.LastActivityByTickets(context.Background(), "org-1", []string{"t-1", "t-2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !got["t-1"].Equal(at) {
		t.Fatalf("got %v, want only t-1 at %v", got, at)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestLastActivityByTickets_NoTicketsSkipsTheQuery(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	got, err := repo.NewRepository(pg.New(db)).LastActivityByTickets(context.Background(), "org-1", nil)
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v; want empty, nil", got, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
