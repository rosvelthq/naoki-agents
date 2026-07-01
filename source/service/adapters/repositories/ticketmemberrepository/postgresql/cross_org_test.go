package postgresql_test

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/ticketmemberrepository/postgresql"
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

func TestListByTicketID_ScopedToCurrentOrganization(t *testing.T) {
	const ticketID = "t-1"
	now := time.Now()

	repoA, mockA, cleanupA := setupOrg(t, orgA)
	defer cleanupA()
	mockA.ExpectQuery("FROM tkt_ticket_members").
		WithArgs(orgA, ticketID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "organization_id", "ticket_id", "account_id", "created_at",
		}).AddRow("tm-1", orgA, ticketID, "acct-1", now))

	gotA, err := repoA.ListByTicketID(context.Background(), ticketID)
	if err != nil {
		t.Fatalf("org A ListByTicketID: %v", err)
	}
	if len(gotA) != 1 || gotA[0].OrganizationID != orgA {
		t.Fatalf("org A members = %+v", gotA)
	}

	repoB, mockB, cleanupB := setupOrg(t, orgB)
	defer cleanupB()
	mockB.ExpectQuery("FROM tkt_ticket_members").
		WithArgs(orgB, ticketID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "organization_id", "ticket_id", "account_id", "created_at",
		}))

	gotB, err := repoB.ListByTicketID(context.Background(), ticketID)
	if err != nil {
		t.Fatalf("org B ListByTicketID: %v", err)
	}
	if len(gotB) != 0 {
		t.Fatalf("expected no cross-org members, got %+v", gotB)
	}
}
