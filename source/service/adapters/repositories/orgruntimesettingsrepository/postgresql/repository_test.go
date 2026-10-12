package postgresql_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/orgruntimesettingsrepository/postgresql"
	pg "naokiagents/service/infrastructure/postgresql"
)

func TestGetMissingRowReturnsPlatformDefault(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mock.ExpectQuery("SELECT preview_ttl_minutes").WithArgs("00000000-0000-0000-0000-000000000001").WillReturnError(sql.ErrNoRows)

	settings, err := repo.NewRepository(pg.New(db)).Get(context.Background(), "00000000-0000-0000-0000-000000000001")
	if err != nil {
		t.Fatal(err)
	}
	if settings.PreviewTTLMinutes != nil {
		t.Fatalf("preview ttl = %v, want nil platform default", *settings.PreviewTTLMinutes)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
