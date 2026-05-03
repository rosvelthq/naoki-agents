package postgresql_test

import (
	"context"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"

	repo "naokiagents/service/adapters/repositories/ticketdecompositionrepository/postgresql"
	"naokiagents/service/core/domain/ticketdecomposition"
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

func TestCreate_Success(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("INSERT INTO ticket_decompositions").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("d-1"))

	ref := "job-1"
	id, err := r.Create(context.Background(), ticketdecomposition.Attempt{
		ParentTicketID: "p-1",
		JobID:          "job-1",
		Summary:        "split into auth + ui",
		Reasoning:      "two distinct surfaces",
		ChildTicketIDs: []string{"c-1", "c-2"},
		Source:         ticketdecomposition.SourceAutomated,
		SourceRef:      &ref,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != "d-1" {
		t.Errorf("id = %q, want %q", id, "d-1")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestCreate_DefaultsSourceWhenEmpty(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("INSERT INTO ticket_decompositions").
		WithArgs("p-1", "job-1", "", "", anyArg{}, string(ticketdecomposition.SourceAutomated), anyArg{}).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("d-2"))

	if _, err := r.Create(context.Background(), ticketdecomposition.Attempt{
		ParentTicketID: "p-1",
		JobID:          "job-1",
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestCreate_DBError(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("INSERT INTO ticket_decompositions").
		WillReturnError(errors.New("db error"))

	if _, err := r.Create(context.Background(), ticketdecomposition.Attempt{
		ParentTicketID: "p-1",
		JobID:          "job-1",
	}); err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestGetLatestForParent_Success(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	now := time.Now().UTC()
	mock.ExpectQuery("SELECT (.+) FROM ticket_decompositions").
		WithArgs("p-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "parent_ticket_id", "job_id", "summary", "reasoning",
			"child_ticket_ids", "source", "source_ref", "created_at",
		}).AddRow(
			"d-9", "p-1", "job-1", "summary", "reasoning",
			pq.Array([]string{"c-1", "c-2"}), "AUTOMATED", "job-1", now,
		))

	got, err := r.GetLatestForParent(context.Background(), "p-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got == nil {
		t.Fatal("expected attempt, got nil")
	}
	if got.ID != "d-9" || got.ParentTicketID != "p-1" {
		t.Errorf("unexpected attempt: %+v", got)
	}
	if len(got.ChildTicketIDs) != 2 || got.ChildTicketIDs[0] != "c-1" {
		t.Errorf("ChildTicketIDs = %v", got.ChildTicketIDs)
	}
	if got.Source != ticketdecomposition.SourceAutomated {
		t.Errorf("Source = %q", got.Source)
	}
	if got.SourceRef == nil || *got.SourceRef != "job-1" {
		t.Errorf("SourceRef = %v", got.SourceRef)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unmet expectations: %v", err)
	}
}

func TestGetLatestForParent_NotFound(t *testing.T) {
	r, mock, cleanup := setup(t)
	defer cleanup()

	mock.ExpectQuery("SELECT (.+) FROM ticket_decompositions").
		WithArgs("p-missing").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "parent_ticket_id", "job_id", "summary", "reasoning",
			"child_ticket_ids", "source", "source_ref", "created_at",
		}))

	got, err := r.GetLatestForParent(context.Background(), "p-missing")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != nil {
		t.Errorf("expected nil, got %+v", got)
	}
}

// anyArg matches any driver value — used for empty arrays / null source_ref
// where the exact wire encoding (pq.StringArray vs nil) is implementation
// detail of the driver.
type anyArg struct{}

func (anyArg) Match(driver.Value) bool { return true }
