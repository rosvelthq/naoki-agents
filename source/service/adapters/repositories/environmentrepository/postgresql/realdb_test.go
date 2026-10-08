package postgresql_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"

	repo "naokiagents/service/adapters/repositories/environmentrepository/postgresql"
	"naokiagents/service/core/domain/environment"
	pg "naokiagents/service/infrastructure/postgresql"
)

// Runs against a scratch database that already has the migrations applied;
// MEM_TEST_DATABASE_URL points at it. Skipped when unset.
func realDB(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("MEM_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("MEM_TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

type org string

func (o org) ID() string { return string(o) }

// A fresh row has no phase (NULL): Insert must read it back like every other
// read does. It once scanned NULL into a string and no preview could start.
func TestRealDB_InsertReadsANullPhaseAndSetPhaseRoundTrips(t *testing.T) {
	ctx := context.Background()
	db := realDB(t)
	var orgID, projectID, repoID string
	if err := db.QueryRow(`SELECT p.organization_id, p.id, l.repository_id FROM prj_projects p JOIN vcs_links l ON l.project_id = p.id LIMIT 1`).Scan(&orgID, &projectID, &repoID); err != nil {
		t.Skipf("no project with a linked repository to attach to: %v", err)
	}
	r := repo.NewRepository(pg.New(db), org(orgID))

	row, err := r.Insert(ctx, environment.Environment{ProjectID: projectID, RepositoryID: repoID, Branch: "main", Status: environment.StatusBooting})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec(`DELETE FROM orc_environments WHERE id = $1`, row.ID) })
	if row.Phase != "" {
		t.Fatalf("phase = %q, want empty on a fresh row", row.Phase)
	}

	if err := r.SetPhase(ctx, row.ID, environment.PhaseInstalling); err != nil {
		t.Fatal(err)
	}
	got, err := r.GetByID(ctx, row.ID)
	if err != nil || got.Phase != environment.PhaseInstalling {
		t.Fatalf("got %+v, %v; want phase installing", got, err)
	}
	if err := r.SetPhase(ctx, row.ID, ""); err != nil {
		t.Fatal(err)
	}
	got, err = r.GetByID(ctx, row.ID)
	if err != nil || got.Phase != "" {
		t.Fatalf("got %+v, %v; want phase cleared", got, err)
	}
}
