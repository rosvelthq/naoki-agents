package postgresql_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/projectrepository/postgresql"
	"naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/domain/project"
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

func TestGetByID_SameProjectIDDifferentOrgs(t *testing.T) {
	const sharedID = "p-shared"

	repoA, mockA, cleanupA := setupOrg(t, orgA)
	defer cleanupA()
	mockA.ExpectQuery("SELECT id, name, description, organization_id").
		WithArgs(orgA, sharedID).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "description", "organization_id"}).
			AddRow(sharedID, "osaka-webapp", "", orgA))

	gotA, err := repoA.GetByID(context.Background(), sharedID)
	if err != nil {
		t.Fatalf("org A GetByID: %v", err)
	}
	if gotA == nil || gotA.Name != "osaka-webapp" || gotA.OrganizationID != orgA {
		t.Fatalf("org A project = %+v", gotA)
	}

	repoB, mockB, cleanupB := setupOrg(t, orgB)
	defer cleanupB()
	mockB.ExpectQuery("SELECT id, name, description, organization_id").
		WithArgs(orgB, sharedID).
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "description", "organization_id"}).
			AddRow(sharedID, "berlin-webapp", "", orgB))

	gotB, err := repoB.GetByID(context.Background(), sharedID)
	if err != nil {
		t.Fatalf("org B GetByID: %v", err)
	}
	if gotB == nil || gotB.Name != "berlin-webapp" || gotB.OrganizationID != orgB {
		t.Fatalf("org B project = %+v", gotB)
	}
}

func TestGetByID_CrossOrgReturnsNil(t *testing.T) {
	r, mock, cleanup := setupOrg(t, orgA)
	defer cleanup()

	mock.ExpectQuery("SELECT id, name, description, organization_id").
		WithArgs(orgA, "p-other-org").
		WillReturnError(sql.ErrNoRows)

	got, err := r.GetByID(context.Background(), "p-other-org")
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil for cross-org row, got %+v", got)
	}
}

func TestCreate_SameNameAllowedInDifferentOrgs(t *testing.T) {
	repoA, mockA, cleanupA := setupOrg(t, orgA)
	defer cleanupA()
	mockA.ExpectQuery("INSERT INTO prj_projects").
		WithArgs("webapp", "", orgA).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("p-a"))

	idA, err := repoA.Create(context.Background(), project.Project{Name: "webapp"})
	if err != nil {
		t.Fatalf("org A create: %v", err)
	}
	if idA != "p-a" {
		t.Fatalf("idA = %q", idA)
	}

	repoB, mockB, cleanupB := setupOrg(t, orgB)
	defer cleanupB()
	mockB.ExpectQuery("INSERT INTO prj_projects").
		WithArgs("webapp", "", orgB).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("p-b"))

	idB, err := repoB.Create(context.Background(), project.Project{Name: "webapp"})
	if err != nil {
		t.Fatalf("org B create: %v", err)
	}
	if idB != "p-b" {
		t.Fatalf("idB = %q", idB)
	}
}
