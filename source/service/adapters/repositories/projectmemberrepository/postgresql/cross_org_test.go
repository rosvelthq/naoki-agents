package postgresql_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/projectmemberrepository/postgresql"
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

func TestGet_ScopedToCurrentOrganization(t *testing.T) {
	const projectID = "p-1"
	const accountID = "acct-1"

	repoA, mockA, cleanupA := setupOrg(t, orgA)
	defer cleanupA()
	mockA.ExpectQuery("FROM prj_members").
		WithArgs(orgA, projectID, accountID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "organization_id", "project_id", "account_id", "role_id",
		}).AddRow("mem-1", orgA, projectID, accountID, "role-1"))

	gotA, err := repoA.Get(context.Background(), projectID, accountID)
	if err != nil {
		t.Fatalf("org A Get: %v", err)
	}
	if gotA == nil || gotA.OrganizationID != orgA {
		t.Fatalf("org A member = %+v", gotA)
	}

	repoB, mockB, cleanupB := setupOrg(t, orgB)
	defer cleanupB()
	mockB.ExpectQuery("FROM prj_members").
		WithArgs(orgB, projectID, accountID).
		WillReturnError(sql.ErrNoRows)

	gotB, err := repoB.Get(context.Background(), projectID, accountID)
	if err != nil {
		t.Fatalf("org B Get: %v", err)
	}
	if gotB != nil {
		t.Fatalf("expected nil cross-org member, got %+v", gotB)
	}
}
