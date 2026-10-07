package postgresql_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"

	repo "naokiagents/service/adapters/repositories/orgnoterepository/postgresql"
	"naokiagents/service/core/domain/memory"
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

func mkOrg(t *testing.T, db *sql.DB, ns string) string {
	t.Helper()
	var acc, org string
	if err := db.QueryRow(`INSERT INTO idn_accounts (rid, name) VALUES (gen_random_uuid(), $1) RETURNING id`, ns).Scan(&acc); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO org_organizations (name, namespace, creator_account_id) VALUES ($1,$1,$2) RETURNING id`, ns, acc).Scan(&org); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Exec(`DELETE FROM org_organizations WHERE id = $1`, org)
		db.Exec(`DELETE FROM idn_accounts WHERE id = $1`, acc)
	})
	return org
}

// A note created for org A is never returned by any method called with org B.
func TestRealDB_NoteOfOrgAIsInvisibleToOrgB(t *testing.T) {
	ctx := context.Background()
	db := realDB(t)
	r := repo.NewRepository(pg.New(db))
	a, b := mkOrg(t, db, "mem-iso-a"), mkOrg(t, db, "mem-iso-b")

	n := memory.OrgNote{
		OrganizationID: a, Kind: memory.NoteLesson, Status: memory.NoteActive, Origin: memory.OriginAgent,
		Title: "Use pnpm", Body: "The repo uses pnpm workspaces", Tags: []string{"node"},
		ContentHash: memory.ContentHash("pnpm"),
		Sources:     []memory.NoteSource{{Kind: memory.SourceJob, RefID: "j1", Excerpt: "x"}},
	}
	id, err := r.Create(ctx, a, n)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Create(ctx, a, n); err != memory.ErrDuplicateNote {
		t.Fatalf("second create = %v, want ErrDuplicateNote", err)
	}

	got, err := r.Get(ctx, a, id)
	if err != nil || got == nil || len(got.Sources) != 1 || got.Sources[0].RefID != "j1" {
		t.Fatalf("org A Get = %+v, %v", got, err)
	}
	if got, err := r.Get(ctx, b, id); err != nil || got != nil {
		t.Fatalf("org B Get = %+v, %v", got, err)
	}
	if refs, _ := r.ListIndex(ctx, a, memory.OrgScope{}); len(refs) != 1 {
		t.Fatalf("org A index = %v", refs)
	}
	if refs, err := r.ListIndex(ctx, b, memory.OrgScope{}); err != nil || len(refs) != 0 {
		t.Fatalf("org B index = %v, %v", refs, err)
	}
	if refs, _ := r.Search(ctx, a, memory.OrgScope{}, "pnpm", nil, 5); len(refs) != 1 {
		t.Fatalf("org A search = %v", refs)
	}
	if refs, err := r.Search(ctx, b, memory.OrgScope{}, "pnpm", nil, 5); err != nil || len(refs) != 0 {
		t.Fatalf("org B search = %v, %v", refs, err)
	}
	if err := r.ApplyCounters(ctx, b, []memory.CounterDelta{{NoteID: id, Uses: 5}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.Get(ctx, a, id); got.Uses != 0 {
		t.Fatalf("org B bumped org A's counters: %d", got.Uses)
	}
	if err := r.Archive(ctx, b, id); err != memory.ErrNoteNotFound {
		t.Fatalf("org B Archive = %v, want ErrNoteNotFound", err)
	}
	if got, _ := r.Get(ctx, a, id); got.Status != memory.NoteActive {
		t.Fatalf("org B archived org A's note")
	}

	if err := r.ApplyCounters(ctx, a, []memory.CounterDelta{{NoteID: id, Uses: 2, Helpful: 1}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.Get(ctx, a, id); got.Uses != 2 || got.Helpful != 1 || got.LastUsedAt == nil {
		t.Fatalf("counters = %+v", got)
	}
	if err := r.Archive(ctx, a, id); err != nil {
		t.Fatal(err)
	}
	if refs, _ := r.ListIndex(ctx, a, memory.OrgScope{}); len(refs) != 0 {
		t.Fatalf("archived note still indexed: %v", refs)
	}
}

func TestRealDB_OneActiveMapPerRepository(t *testing.T) {
	ctx := context.Background()
	db := realDB(t)
	r := repo.NewRepository(pg.New(db))
	org := mkOrg(t, db, "mem-map-org")

	var inst, repoID string
	if err := db.QueryRow(`INSERT INTO vcs_installations (provider, installation_rid, account_rid, account_login, account_type)
		VALUES ('GITHUB', 'mem-map', 1, 'mem-map', 'Organization') RETURNING id`).Scan(&inst); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec(`DELETE FROM vcs_installations WHERE id = $1`, inst) })
	if err := db.QueryRow(`INSERT INTO vcs_repositories (installation_id, repository_rid, full_name) VALUES ($1, 1, 'a/b') RETURNING id`, inst).Scan(&repoID); err != nil {
		t.Fatal(err)
	}

	mk := func(hash string) memory.OrgNote {
		return memory.OrgNote{
			OrganizationID: org, RepositoryID: repoID, Kind: memory.NoteMap, Status: memory.NoteActive,
			Origin: memory.OriginRepoDoc, Title: "Repo map", Body: "src/ holds code", ContentHash: hash,
		}
	}
	first, err := r.Create(ctx, org, mk("m1"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Create(ctx, org, mk("m2")); err != memory.ErrActiveMapExists {
		t.Fatalf("second active map = %v, want ErrActiveMapExists", err)
	}
	if got, _ := r.Get(ctx, org, first); got == nil || got.Trust != memory.TrustRepoDoc {
		t.Fatalf("stored map = %+v", got)
	}
	if err := r.Archive(ctx, org, first); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Create(ctx, org, mk("m2")); err != nil {
		t.Fatalf("map after archiving the old one: %v", err)
	}
	noRepo := mk("m3")
	noRepo.RepositoryID = ""
	if _, err := r.Create(ctx, org, noRepo); err == nil {
		t.Fatal("map without a repository accepted")
	}
}

func TestRealDB_SupersedeArchivesAndPointsToTheNewNote(t *testing.T) {
	ctx := context.Background()
	db := realDB(t)
	r := repo.NewRepository(pg.New(db))
	a, b := mkOrg(t, db, "mem-sup-a"), mkOrg(t, db, "mem-sup-b")

	mk := func(org, hash string) memory.OrgNote {
		return memory.OrgNote{
			OrganizationID: org, Kind: memory.NoteLesson, Status: memory.NoteActive, Origin: memory.OriginAgent,
			Title: "How this repository runs", Body: "body " + hash, ContentHash: hash,
		}
	}
	oldID, err := r.Create(ctx, a, mk(a, "s1"))
	if err != nil {
		t.Fatal(err)
	}
	newID, err := r.Create(ctx, a, mk(a, "s2"))
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := r.Create(ctx, b, mk(b, "s3"))
	if err != nil {
		t.Fatal(err)
	}

	if err := r.Supersede(ctx, b, oldID, newID); err != memory.ErrNoteNotFound {
		t.Fatalf("org B superseding org A's note = %v", err)
	}
	if err := r.Supersede(ctx, a, oldID, foreign); err != memory.ErrNoteNotFound {
		t.Fatalf("pointing at another org's note = %v", err)
	}
	if err := r.Supersede(ctx, a, oldID, newID); err != nil {
		t.Fatal(err)
	}
	got, err := r.Get(ctx, a, oldID)
	if err != nil || got == nil || got.Status != memory.NoteArchived || got.SupersededBy != newID {
		t.Fatalf("superseded note = %+v, %v", got, err)
	}
	if err := r.Supersede(ctx, a, oldID, newID); err != memory.ErrNoteNotFound {
		t.Fatalf("second supersede = %v", err)
	}
}
