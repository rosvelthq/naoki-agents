package postgresql_test

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/projectvariables/postgresql"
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

func TestUpsert_SensitiveRequiresKey(t *testing.T) {
	r, _, cleanup := setup(t, "", "")
	defer cleanup()
	err := r.Upsert(context.Background(), variable.Variable{
		ProjectID: "p", RepositoryID: "r", Name: "SECRET", Sensitive: true, Value: "x",
	}, []variable.ValueTarget{variable.ValueTargetDevelopment})
	if err == nil {
		t.Fatal("expected error when key missing")
	}
}

func TestUpsert_OneWayRejectsDemotion(t *testing.T) {
	r, mock, cleanup := setup(t, "k", "v1")
	defer cleanup()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT sensitive FROM wsp_variables`).
		WithArgs("org-1", "p", "r", "SECRET", "development").
		WillReturnRows(sqlmock.NewRows([]string{"sensitive"}).AddRow(true))
	mock.ExpectRollback()

	err := r.Upsert(context.Background(), variable.Variable{
		ProjectID: "p", RepositoryID: "r", Name: "SECRET", Sensitive: false, Value: "plain",
	}, []variable.ValueTarget{variable.ValueTargetDevelopment})
	if !errors.Is(err, variable.ErrSensitiveOneWay) {
		t.Fatalf("want ErrSensitiveOneWay, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestResolveInjectMap_EmptyKeyWithSensitiveFails(t *testing.T) {
	r, mock, cleanup := setup(t, "", "")
	defer cleanup()
	mock.ExpectQuery(`SELECT COUNT`).
		WithArgs("org-1", "p", "r", "development").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	_, err := r.ResolveInjectMap(context.Background(), "p", "r", variable.ValueTargetDevelopment, "")
	if err == nil {
		t.Fatal("expected fail-fast when sensitive rows exist without key")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestResolveInjectMap_EmptyKeyPlaintextOnly(t *testing.T) {
	r, mock, cleanup := setup(t, "", "")
	defer cleanup()
	mock.ExpectQuery(`SELECT COUNT`).
		WithArgs("org-1", "p", "r", "development").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`SELECT name, sensitive, value`).
		WithArgs("org-1", "p", "r", "development").
		WillReturnRows(sqlmock.NewRows([]string{"name", "sensitive", "value", "dec"}).
			AddRow("FOO", false, "bar", nil))

	got, err := r.ResolveInjectMap(context.Background(), "p", "r", variable.ValueTargetDevelopment, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got["FOO"] != "bar" {
		t.Fatalf("got %v", got)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
