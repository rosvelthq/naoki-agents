package postgresql_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/ticketeventrepository/postgresql"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	pg "naokiagents/service/infrastructure/postgresql"
)

const (
	orgA = "org-a"
	orgB = "org-b"
)

func setupOrg(t *testing.T, orgID string) (*repo.Repository, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	return repo.NewRepository(pg.New(db), currentorganization.New(orgID)), mock, func() { db.Close() }
}

func TestGetByID_ScopedToCurrentOrganization(t *testing.T) {
	const eventID = "evt-1"
	now := time.Now()

	repoA, mockA, cleanupA := setupOrg(t, orgA)
	defer cleanupA()
	mockA.ExpectQuery("FROM tkt_events").
		WithArgs(orgA, eventID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "organization_id", "ticket_id", "job_id", "kind", "status", "payload", "created_at",
		}).AddRow(eventID, orgA, "t-1", nil, "NOTE", "INFO", []byte(`{}`), now))

	gotA, err := repoA.GetByID(context.Background(), eventID)
	if err != nil {
		t.Fatalf("org A GetByID: %v", err)
	}
	if gotA == nil || gotA.OrganizationID != orgA {
		t.Fatalf("org A event = %+v", gotA)
	}

	repoB, mockB, cleanupB := setupOrg(t, orgB)
	defer cleanupB()
	mockB.ExpectQuery("FROM tkt_events").
		WithArgs(orgB, eventID).
		WillReturnError(sql.ErrNoRows)

	gotB, err := repoB.GetByID(context.Background(), eventID)
	if err != nil {
		t.Fatalf("org B GetByID: %v", err)
	}
	if gotB != nil {
		t.Fatalf("expected nil cross-org event, got %+v", gotB)
	}
}
