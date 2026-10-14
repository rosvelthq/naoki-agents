package postgresql_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/ticketrepository/postgresql"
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
	return repo.NewRepository(pg.New(db), currentorganization.New(orgID), &fakeConversations{}), mock, func() { db.Close() }
}

func TestGetByID_ScopedToCurrentOrganization(t *testing.T) {
	const ticketID = "t-1"

	repoA, mockA, cleanupA := setupOrg(t, orgA)
	defer cleanupA()
	now := time.Now()
	mockA.ExpectQuery("SELECT t.id, t.organization_id").
		WithArgs(orgA, ticketID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "organization_id", "ticket_tracker_id", "kind", "status", "substatus", "name", "description", "priority",
			"confidence", "effort", "creator_account_id", "agent_id", "due_date", "purpose", "agentic",
			"active_value_target", "active_run_mode",
			"origin_thread_id", "origin_position",
			"created_at", "updated_at",
		}).AddRow(ticketID, orgA, "tt-1", "STANDARD", "BACKLOG", "BACKLOG", "osaka task", "desc", 1,
			nil, nil, nil, nil, nil, nil, nil, "development", "run", "thread-1", int64(7), now, now))

	gotA, err := repoA.GetByID(context.Background(), ticketID)
	if err != nil {
		t.Fatalf("org A GetByID: %v", err)
	}
	if gotA == nil || gotA.OrganizationID != orgA || gotA.Name != "osaka task" {
		t.Fatalf("org A ticket = %+v", gotA)
	}
	if gotA.Origin == nil || gotA.Origin.ThreadID != "thread-1" || gotA.Origin.Position != 7 {
		t.Fatalf("org A origin = %+v", gotA.Origin)
	}

	repoB, mockB, cleanupB := setupOrg(t, orgB)
	defer cleanupB()
	mockB.ExpectQuery("SELECT t.id, t.organization_id").
		WithArgs(orgB, ticketID).
		WillReturnError(sql.ErrNoRows)

	gotB, err := repoB.GetByID(context.Background(), ticketID)
	if err != nil {
		t.Fatalf("org B GetByID: %v", err)
	}
	if gotB != nil {
		t.Fatalf("expected nil cross-org ticket, got %+v", gotB)
	}
}
