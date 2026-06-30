package postgresql_test

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	repo "naokiagents/service/adapters/repositories/vcsrepositorylinkrepository/postgresql"
	pg "naokiagents/service/infrastructure/postgresql"
)

func TestPlatformLookup_ListOrganizationIDsByRepositoryID(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	r := repo.NewPlatformLookup(pg.New(db))
	mock.ExpectQuery("SELECT DISTINCT organization_id FROM vcs_links").
		WithArgs("repo-1").
		WillReturnRows(sqlmock.NewRows([]string{"organization_id"}).
			AddRow("org-a").
			AddRow("org-b"))

	got, err := r.ListOrganizationIDsByRepositoryID(context.Background(), "repo-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "org-a" || got[1] != "org-b" {
		t.Fatalf("orgs = %#v", got)
	}
}
