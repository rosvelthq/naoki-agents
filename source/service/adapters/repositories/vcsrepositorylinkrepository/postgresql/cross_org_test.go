package postgresql_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/vcsrepositorylinkrepository/postgresql"
	"naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/domain/vcs"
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

func TestCreate_SameRepositoryLinkedInTwoOrgs(t *testing.T) {
	const repoID = "repo-global-1"

	repoA, mockA, cleanupA := setupOrg(t, orgA)
	defer cleanupA()
	mockA.ExpectQuery("INSERT INTO vcs_links").
		WithArgs(orgA, "proj-a", repoID, "main", "acct-1").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("link-a"))

	idA, err := repoA.Create(context.Background(), vcs.RepositoryLink{
		ProjectID: "proj-a", RepositoryID: repoID, CreatedByUserID: "acct-1",
	})
	if err != nil {
		t.Fatalf("org A create: %v", err)
	}
	if idA != "link-a" {
		t.Fatalf("idA = %q", idA)
	}

	repoB, mockB, cleanupB := setupOrg(t, orgB)
	defer cleanupB()
	mockB.ExpectQuery("INSERT INTO vcs_links").
		WithArgs(orgB, "proj-b", repoID, "main", "acct-2").
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("link-b"))

	idB, err := repoB.Create(context.Background(), vcs.RepositoryLink{
		ProjectID: "proj-b", RepositoryID: repoID, CreatedByUserID: "acct-2",
	})
	if err != nil {
		t.Fatalf("org B create: %v", err)
	}
	if idB != "link-b" {
		t.Fatalf("idB = %q", idB)
	}
}

func TestGetByID_CrossOrgReturnsNil(t *testing.T) {
	r, mock, cleanup := setupOrg(t, orgA)
	defer cleanup()

	mock.ExpectQuery("FROM vcs_links").
		WithArgs("link-b", orgA).
		WillReturnError(sql.ErrNoRows)

	got, err := r.GetByID(context.Background(), "link-b")
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got != nil {
		t.Fatalf("expected nil, got %+v", got)
	}
}
