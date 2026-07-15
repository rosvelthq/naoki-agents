package postgresql_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/ticketvariableoverlays/postgresql"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/domain/variable"
	pg "naokiagents/service/infrastructure/postgresql"
)

func setup(t *testing.T, key, keyID string) (*repo.Repository, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	r, err := repo.New(pg.New(db), currentorganization.New("org-1"), key, keyID)
	if err != nil {
		t.Fatal(err)
	}
	return r, mock, func() { db.Close() }
}

func TestUpsert_OneWayRejectsDemotion(t *testing.T) {
	r, mock, cleanup := setup(t, "k", "v1")
	defer cleanup()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT sensitive FROM wsp_ticket_variable_overlays`).
		WithArgs("org-1", "t", "r", "SECRET", "development").
		WillReturnRows(sqlmock.NewRows([]string{"sensitive"}).AddRow(true))
	mock.ExpectRollback()

	err := r.Upsert(context.Background(), variable.Overlay{
		TicketID: "t", RepositoryID: "r", Name: "SECRET",
		ValueTarget: variable.ValueTargetDevelopment, Sensitive: false, Value: "plain",
	})
	if !errors.Is(err, variable.ErrSensitiveOneWay) {
		t.Fatalf("want ErrSensitiveOneWay, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestUpsert_SensitiveRequiresKey(t *testing.T) {
	r, mock, cleanup := setup(t, "", "")
	defer cleanup()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT sensitive FROM wsp_ticket_variable_overlays`).
		WithArgs("org-1", "t", "r", "SECRET", "development").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()

	err := r.Upsert(context.Background(), variable.Overlay{
		TicketID: "t", RepositoryID: "r", Name: "SECRET",
		ValueTarget: variable.ValueTargetDevelopment, Sensitive: true, Value: "x",
	})
	if err == nil {
		t.Fatal("expected error when key missing")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestUpsert_InsertNewNonSensitive(t *testing.T) {
	r, mock, cleanup := setup(t, "k", "v1")
	defer cleanup()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT sensitive FROM wsp_ticket_variable_overlays`).
		WithArgs("org-1", "t", "r", "FOO", "development").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectExec(`INSERT INTO wsp_ticket_variable_overlays`).
		WithArgs("org-1", "t", "r", "FOO", "development", "bar").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	err := r.Upsert(context.Background(), variable.Overlay{
		TicketID: "t", RepositoryID: "r", Name: "FOO",
		ValueTarget: variable.ValueTargetDevelopment, Sensitive: false, Value: "bar",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

// The overlay upsert keys ON CONFLICT on value_target, so overriding one target
// never overwrites the same ticket/name at another target. Parity guard with
// the project-variable store.
func TestUpsert_KeysConflictOnValueTarget(t *testing.T) {
	r, mock, cleanup := setup(t, "", "")
	defer cleanup()

	const conflictOnValueTarget = `ON CONFLICT \(organization_id, ticket_id, repository_id, name, value_target\) DO UPDATE`

	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT sensitive FROM wsp_ticket_variable_overlays`).
		WithArgs("org-1", "t", "r", "FOO", "production").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectExec(conflictOnValueTarget).
		WithArgs("org-1", "t", "r", "FOO", "production", "bar").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	err := r.Upsert(context.Background(), variable.Overlay{
		TicketID: "t", RepositoryID: "r", Name: "FOO",
		ValueTarget: variable.ValueTargetProduction, Sensitive: false, Value: "bar",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
