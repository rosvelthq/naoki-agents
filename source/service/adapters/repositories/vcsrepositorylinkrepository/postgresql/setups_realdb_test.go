package postgresql_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"

	repo "naokiagents/service/adapters/repositories/vcsrepositorylinkrepository/postgresql"
	"naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/domain/vcs"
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

// Every nullable column (error, job, link, creator) starts NULL and must read
// back as empty; Advance stores the reason only on failure and keeps the link.
func TestRealDB_SetupLifecycle(t *testing.T) {
	ctx := context.Background()
	db := realDB(t)
	var orgID, projectID string
	if err := db.QueryRow(`SELECT organization_id, id FROM prj_projects LIMIT 1`).Scan(&orgID, &projectID); err != nil {
		t.Skipf("no project to attach to: %v", err)
	}
	r := repo.NewSetupRepository(pg.New(db), currentorganization.New(orgID))
	const tmpl = "01a11c82-e775-741b-b694-91caeaf339aa"

	id, err := r.Create(ctx, vcs.LinkSetup{ProjectID: projectID, TemplateID: tmpl, RepositoryName: "realdb-setup"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec(`DELETE FROM vcs_link_setups WHERE id = $1`, id) })

	got, err := r.GetByID(ctx, id)
	if err != nil || got == nil || got.Stage != vcs.LinkSetupQueued || got.Error != "" || got.JobID != "" || got.LinkID != "" {
		t.Fatalf("fresh setup = %+v, %v", got, err)
	}
	const job, link = "01a11d57-d5c3-7e00-bf30-275861c94315", "01a11d58-4db6-7051-848f-cb1025c26745"
	if err := r.SetJob(ctx, id, job); err != nil {
		t.Fatal(err)
	}
	if err := r.Advance(ctx, id, vcs.LinkSetupInstalling, "ignored unless failed", ""); err != nil {
		t.Fatal(err)
	}
	if err := r.Advance(ctx, id, vcs.LinkSetupLinked, "", link); err != nil {
		t.Fatal(err)
	}
	if err := r.Advance(ctx, id, vcs.LinkSetupFailed, "boom", ""); err != nil {
		t.Fatal(err)
	}
	list, err := r.ListByProject(ctx, projectID, 5)
	if err != nil || len(list) == 0 || list[0].ID != id {
		t.Fatalf("list = %+v, %v; want the new setup first", list, err)
	}
	s := list[0]
	if s.Stage != vcs.LinkSetupFailed || s.Error != "boom" || s.JobID != job || s.LinkID != link {
		t.Fatalf("setup = %+v; want failed/boom with job and link kept", s)
	}
	if err := r.Remove(ctx, id); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.GetByID(ctx, id); got != nil {
		t.Fatalf("removed setup still there: %+v", got)
	}
}
