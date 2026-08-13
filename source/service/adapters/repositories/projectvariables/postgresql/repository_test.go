package postgresql_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
		WithArgs("org-1:p:r:SECRET:development").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(`SELECT id, sensitive FROM wsp_variables`).
		WithArgs("org-1", "p", "r", "SECRET", "development").
		WillReturnRows(sqlmock.NewRows([]string{"id", "sensitive"}).AddRow("var-1", true))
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

// A new target must never overwrite an existing one: the upsert issues one
// INSERT per target, each carrying its own value_target and keyed on
// (organization_id, project_id, repository_id, name, value_target) in
// ON CONFLICT. This is the store-level guard for the "different target
// overwrites the existing value" bug.
func TestUpsert_MultiTarget_WritesEachTargetIndependently(t *testing.T) {
	r, mock, cleanup := setup(t, "", "")
	defer cleanup()

	const conflictOnValueTarget = `ON CONFLICT \(organization_id, project_id, repository_id, name, value_target\) DO UPDATE`

	mock.ExpectBegin()
	for i, target := range []string{"development", "production"} {
		mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
			WithArgs("org-1:p:r:FOO:" + target).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectQuery(`SELECT id, sensitive FROM wsp_variables`).
			WithArgs("org-1", "p", "r", "FOO", target).
			WillReturnError(sql.ErrNoRows)
		variableID := fmt.Sprintf("var-%d", i)
		mock.ExpectQuery(`SELECT uuidv7`).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(variableID))
		mock.ExpectExec(conflictOnValueTarget).
			WithArgs("org-1", variableID, "p", "r", "FOO", target, "val", "literal").
			WillReturnResult(sqlmock.NewResult(0, 1))
	}
	mock.ExpectCommit()

	err := r.Upsert(context.Background(), variable.Variable{
		ProjectID: "p", RepositoryID: "r", Name: "FOO", Sensitive: false, Value: "val",
	}, []variable.ValueTarget{variable.ValueTargetDevelopment, variable.ValueTargetProduction})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

// The non-sensitive upsert must not clobber a sensitive row of the same
// (name, target): the UPDATE is guarded by `sensitive = false`, so a 0-row
// result surfaces ErrSensitiveOneWay instead of silently downgrading.
func TestUpsert_NonSensitiveOverSensitiveIsRejected(t *testing.T) {
	r, mock, cleanup := setup(t, "", "")
	defer cleanup()

	mock.ExpectBegin()
	mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
		WithArgs("org-1:p:r:FOO:development").
		WillReturnResult(sqlmock.NewResult(0, 1))
	// Lock reports no existing row (race: the sensitive row lands between lock
	// and insert), so the guarded UPDATE affects zero rows.
	mock.ExpectQuery(`SELECT id, sensitive FROM wsp_variables`).
		WithArgs("org-1", "p", "r", "FOO", "development").
		WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(`SELECT uuidv7`).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("var-1"))
	mock.ExpectExec(`INSERT INTO wsp_variables`).
		WithArgs("org-1", "var-1", "p", "r", "FOO", "development", "val", "literal").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()

	err := r.Upsert(context.Background(), variable.Variable{
		ProjectID: "p", RepositoryID: "r", Name: "FOO", Sensitive: false, Value: "val",
	}, []variable.ValueTarget{variable.ValueTargetDevelopment})
	if !errors.Is(err, variable.ErrSensitiveOneWay) {
		t.Fatalf("want ErrSensitiveOneWay, got %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

// A sensitive upsert encrypts per target and reuses the same value_target
// conflict key, so distinct targets remain independent rows.
func TestUpsert_SensitiveMultiTarget_EncryptsPerTarget(t *testing.T) {
	r, mock, cleanup := setup(t, "k", "v1")
	defer cleanup()

	const conflictOnValueTarget = `ON CONFLICT \(organization_id, project_id, repository_id, name, value_target\) DO UPDATE`

	mock.ExpectBegin()
	for i, target := range []string{"development", "preview"} {
		mock.ExpectExec(`SELECT pg_advisory_xact_lock`).
			WithArgs("org-1:p:r:API_KEY:" + target).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectQuery(`SELECT id, sensitive FROM wsp_variables`).
			WithArgs("org-1", "p", "r", "API_KEY", target).
			WillReturnError(sql.ErrNoRows)
		variableID := fmt.Sprintf("var-%d", i)
		secretID := fmt.Sprintf("secret-%d", i)
		mock.ExpectQuery(`SELECT uuidv7`).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(variableID))
		mock.ExpectQuery(`INSERT INTO wsp_vault_secrets`).
			WithArgs("org-1", "p", variableID, "runtime_value", "s3cr3t", "k", "v1").
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(secretID))
		mock.ExpectExec(conflictOnValueTarget).
			WithArgs("org-1", variableID, "p", "r", "API_KEY", target, "vault_secret", secretID).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`DELETE FROM wsp_vault_secrets`).
			WithArgs("org-1", variableID, "runtime_value").
			WillReturnResult(sqlmock.NewResult(0, 0))
	}
	mock.ExpectCommit()

	err := r.Upsert(context.Background(), variable.Variable{
		ProjectID: "p", RepositoryID: "r", Name: "API_KEY", Sensitive: true, Value: "s3cr3t",
	}, []variable.ValueTarget{variable.ValueTargetDevelopment, variable.ValueTargetPreview})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

// Delete is scoped to a single (name, value_target) so removing one target
// leaves the others intact.
func TestDelete_ScopedToSingleValueTarget(t *testing.T) {
	r, mock, cleanup := setup(t, "", "")
	defer cleanup()

	mock.ExpectBegin()
	mock.ExpectQuery(`DELETE FROM wsp_variables`).
		WithArgs("org-1", "p", "r", "FOO", "production").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("var-1"))
	mock.ExpectExec(`DELETE FROM wsp_vault_secrets`).
		WithArgs("org-1", "var-1").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	if err := r.Delete(context.Background(), "p", "r", "FOO", variable.ValueTargetProduction); err != nil {
		t.Fatalf("unexpected error: %v", err)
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
