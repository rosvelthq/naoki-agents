package postgresql_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/ticketagentrepository/postgresql"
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

func TestGetByTicketID_ScopedToCurrentOrganization(t *testing.T) {
	const ticketID = "t-1"
	now := time.Now()

	repoA, mockA, cleanupA := setupOrg(t, orgA)
	defer cleanupA()
	mockA.ExpectQuery("FROM tkt_ticket_agents").
		WithArgs(orgA, ticketID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "organization_id", "ticket_id", "agent_id", "created_at",
		}).AddRow("ta-1", orgA, ticketID, "agent-1", now))

	gotA, err := repoA.GetByTicketID(context.Background(), ticketID)
	if err != nil {
		t.Fatalf("org A GetByTicketID: %v", err)
	}
	if gotA == nil || gotA.OrganizationID != orgA {
		t.Fatalf("org A assignment = %+v", gotA)
	}

	repoB, mockB, cleanupB := setupOrg(t, orgB)
	defer cleanupB()
	mockB.ExpectQuery("FROM tkt_ticket_agents").
		WithArgs(orgB, ticketID).
		WillReturnError(sql.ErrNoRows)

	gotB, err := repoB.GetByTicketID(context.Background(), ticketID)
	if err != nil {
		t.Fatalf("org B GetByTicketID: %v", err)
	}
	if gotB != nil {
		t.Fatalf("expected nil cross-org assignment, got %+v", gotB)
	}
}
