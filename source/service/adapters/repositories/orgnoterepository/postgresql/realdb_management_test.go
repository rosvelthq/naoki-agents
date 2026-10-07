package postgresql_test

import (
	"context"
	"database/sql"
	"testing"

	repo "naokiagents/service/adapters/repositories/orgnoterepository/postgresql"
	"naokiagents/service/core/domain/memory"
	pg "naokiagents/service/infrastructure/postgresql"
)

// realDBTx runs the test inside one transaction that is always rolled back:
// every row it writes, fixtures included, disappears with it.
func realDBTx(t *testing.T) (context.Context, *sql.Tx) {
	t.Helper()
	db := realDB(t)
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	return pg.WithTx(context.Background(), tx), tx
}

func txRow(t *testing.T, tx *sql.Tx, query string, args ...any) string {
	t.Helper()
	var id string
	if err := tx.QueryRow(query, args...).Scan(&id); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return id
}

// failing runs a statement expected to fail inside a savepoint, so the
// failure does not abort the test's transaction.
func failing(t *testing.T, tx *sql.Tx, fn func() error) error {
	t.Helper()
	if _, err := tx.Exec(`SAVEPOINT expected_failure`); err != nil {
		t.Fatal(err)
	}
	err := fn()
	if _, rbErr := tx.Exec(`ROLLBACK TO SAVEPOINT expected_failure`); rbErr != nil {
		t.Fatal(rbErr)
	}
	return err
}

type mgmtFixture struct {
	account, orgA, orgB, project, otherProject, repoA, repoB string
}

func newMgmtFixture(t *testing.T, tx *sql.Tx) mgmtFixture {
	var f mgmtFixture
	f.account = txRow(t, tx, `INSERT INTO idn_accounts (rid, name) VALUES (gen_random_uuid(), 'mem-f3') RETURNING id`)
	f.orgA = txRow(t, tx, `INSERT INTO org_organizations (name, namespace, creator_account_id) VALUES ('mem-f3-a', 'mem-f3-a', $1) RETURNING id`, f.account)
	f.orgB = txRow(t, tx, `INSERT INTO org_organizations (name, namespace, creator_account_id) VALUES ('mem-f3-b', 'mem-f3-b', $1) RETURNING id`, f.account)
	f.project = txRow(t, tx, `INSERT INTO prj_projects (organization_id, name) VALUES ($1, 'Storefront') RETURNING id`, f.orgA)
	f.otherProject = txRow(t, tx, `INSERT INTO prj_projects (organization_id, name) VALUES ($1, 'Back office') RETURNING id`, f.orgA)
	inst := txRow(t, tx, `INSERT INTO vcs_installations (provider, installation_rid, account_rid, account_login, account_type)
		VALUES ('GITHUB', 'mem-f3', 1, 'mem-f3', 'Organization') RETURNING id`)
	f.repoA = txRow(t, tx, `INSERT INTO vcs_repositories (installation_id, repository_rid, full_name) VALUES ($1, 31, 'acme/api') RETURNING id`, inst)
	f.repoB = txRow(t, tx, `INSERT INTO vcs_repositories (installation_id, repository_rid, full_name) VALUES ($1, 32, 'acme/web') RETURNING id`, inst)
	return f
}

func mgmtNote(org, title string) memory.OrgNote {
	return memory.OrgNote{
		OrganizationID: org, Kind: memory.NoteLesson, Status: memory.NoteActive, Origin: memory.OriginAgent,
		Title: title, Body: "body of " + title, ContentHash: memory.ContentHash(title),
	}
}

func TestRealDB_ManagementIsScopedToTheOrganization(t *testing.T) {
	ctx, tx := realDBTx(t)
	f := newMgmtFixture(t, tx)
	r := repo.NewRepository(pg.New(nil))

	n := mgmtNote(f.orgA, "Use pnpm")
	n.ProjectID, n.RepositoryID = f.project, f.repoA
	id, err := r.Create(ctx, f.orgA, n)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Create(ctx, f.orgB, mgmtNote(f.orgB, "Their lesson")); err != nil {
		t.Fatal(err)
	}

	views, err := r.List(ctx, f.orgA, memory.OrgNoteFilter{Status: memory.NoteActive})
	if err != nil || len(views) != 1 {
		t.Fatalf("list = %+v, %v", views, err)
	}
	if v := views[0]; v.Note.ID != id || v.ProjectName != "Storefront" || v.RepositoryName != "acme/api" {
		t.Fatalf("view = %+v", v)
	}
	if v, err := r.GetView(ctx, f.orgB, id); err != nil || v != nil {
		t.Fatalf("org B GetView = %+v, %v", v, err)
	}
	if v, err := r.GetView(ctx, f.orgA, id); err != nil || v == nil || v.RepositoryName != "acme/api" {
		t.Fatalf("org A GetView = %+v, %v", v, err)
	}

	// Changes from org B never touch org A's note.
	if err := r.UpdateContent(ctx, f.orgB, id, "Hijacked", "x", "h"); err != memory.ErrNoteNotFound {
		t.Fatalf("org B UpdateContent = %v", err)
	}
	if err := r.SetStatus(ctx, f.orgB, id, []memory.NoteStatus{memory.NoteActive}, memory.NoteArchived, ""); err != memory.ErrNoteNotFound {
		t.Fatalf("org B SetStatus = %v", err)
	}
	if err := r.Delete(ctx, f.orgB, id); err != memory.ErrNoteNotFound {
		t.Fatalf("org B Delete = %v", err)
	}
	if got, _ := r.Get(ctx, f.orgA, id); got == nil || got.Title != "Use pnpm" || got.Status != memory.NoteActive {
		t.Fatalf("org A note after org B's attempts = %+v", got)
	}
}

func TestRealDB_ListFiltersAndPages(t *testing.T) {
	ctx, tx := realDBTx(t)
	f := newMgmtFixture(t, tx)
	r := repo.NewRepository(pg.New(nil))
	for i, title := range []string{"First lesson", "Second lesson", "Third lesson"} {
		n := mgmtNote(f.orgA, title)
		if i == 2 {
			n.ProjectID = f.project
		}
		if _, err := r.Create(ctx, f.orgA, n); err != nil {
			t.Fatal(err)
		}
	}
	page, err := r.List(ctx, f.orgA, memory.OrgNoteFilter{Status: memory.NoteActive, Limit: 2})
	if err != nil || len(page) != 2 {
		t.Fatalf("page 1 = %+v, %v", page, err)
	}
	last := page[1].Note
	rest, err := r.List(ctx, f.orgA, memory.OrgNoteFilter{Status: memory.NoteActive, Limit: 2, Before: &last.CreatedAt, BeforeID: last.ID})
	if err != nil || len(rest) != 1 || rest[0].Note.ID == page[0].Note.ID || rest[0].Note.ID == last.ID {
		t.Fatalf("page 2 = %+v, %v", rest, err)
	}
	byProject, err := r.List(ctx, f.orgA, memory.OrgNoteFilter{Status: memory.NoteActive, ProjectID: f.project})
	if err != nil || len(byProject) != 1 || byProject[0].Note.Title != "Third lesson" {
		t.Fatalf("by project = %+v, %v", byProject, err)
	}
	maps, err := r.List(ctx, f.orgA, memory.OrgNoteFilter{Status: memory.NoteActive, Kind: memory.NoteMap})
	if err != nil || len(maps) != 0 {
		t.Fatalf("by kind = %+v, %v", maps, err)
	}
}

func TestRealDB_SessionScopeOverLinkedRepositories(t *testing.T) {
	ctx, tx := realDBTx(t)
	f := newMgmtFixture(t, tx)
	r := repo.NewRepository(pg.New(nil))

	mapA := mgmtNote(f.orgA, "Map of api")
	mapA.Kind, mapA.RepositoryID = memory.NoteMap, f.repoA
	doc := mgmtNote(f.orgA, "AGENTS.md of web")
	doc.Kind, doc.Origin, doc.RepositoryID = memory.NoteFact, memory.OriginRepoDoc, f.repoB
	otherProject := mgmtNote(f.orgA, "Other project lesson")
	otherProject.ProjectID = f.otherProject
	naokifile := mgmtNote(f.orgA, "NAOKIFILE only")
	naokifile.Audience = []string{"naokifile"}
	foreignOrg := mgmtNote(f.orgB, "Map of api in org B")
	foreignOrg.Kind, foreignOrg.RepositoryID = memory.NoteMap, f.repoA
	for _, n := range []memory.OrgNote{mapA, doc, otherProject, naokifile, mgmtNote(f.orgA, "Org-wide lesson")} {
		if _, err := r.Create(ctx, f.orgA, n); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.Create(ctx, f.orgB, foreignOrg); err != nil {
		t.Fatal(err)
	}

	scope := memory.OrgScope{ProjectID: f.project, RepositoryIDs: []string{f.repoA, f.repoB}, Audience: "session"}
	repoContext, err := r.ListRepositoryContext(ctx, f.orgA, scope)
	if err != nil || len(repoContext) != 2 {
		t.Fatalf("repository context = %+v, %v", repoContext, err)
	}
	refs, err := r.ListIndex(ctx, f.orgA, scope)
	if err != nil {
		t.Fatal(err)
	}
	titles := map[string]bool{}
	for _, ref := range refs {
		titles[ref.Title] = true
	}
	if len(refs) != 3 || !titles["Map of api"] || !titles["AGENTS.md of web"] || !titles["Org-wide lesson"] {
		t.Fatalf("index = %+v", refs)
	}
	hits, err := r.Search(ctx, f.orgA, scope, "map", nil, 8)
	if err != nil || len(hits) != 1 || hits[0].Title != "Map of api" {
		t.Fatalf("search = %+v, %v", hits, err)
	}
	// An empty repository set keeps only org-wide and project notes.
	refs, err = r.ListIndex(ctx, f.orgA, memory.OrgScope{ProjectID: f.project, RepositoryIDs: []string{}, Audience: "session"})
	if err != nil || len(refs) != 1 || refs[0].Title != "Org-wide lesson" {
		t.Fatalf("index without repositories = %+v, %v", refs, err)
	}
}

func TestRealDB_StatusContentAndProposals(t *testing.T) {
	ctx, tx := realDBTx(t)
	f := newMgmtFixture(t, tx)
	r := repo.NewRepository(pg.New(nil))

	first, err := r.Create(ctx, f.orgA, mgmtNote(f.orgA, "First"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := r.Create(ctx, f.orgA, mgmtNote(f.orgA, "Second"))
	if err != nil {
		t.Fatal(err)
	}
	if err := failing(t, tx, func() error {
		return r.UpdateContent(ctx, f.orgA, second, "First", "x", memory.ContentHash("First"))
	}); err != memory.ErrDuplicateNote {
		t.Fatalf("colliding edit = %v", err)
	}
	if err := r.UpdateContent(ctx, f.orgA, second, "Second, edited", "y", memory.ContentHash("Second, edited")); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.Get(ctx, f.orgA, second); got.Origin != memory.OriginHuman || got.Trust != 100 || got.Title != "Second, edited" {
		t.Fatalf("edited = %+v", got)
	}

	if err := r.SetStatus(ctx, f.orgA, first, []memory.NoteStatus{memory.NoteActive}, memory.NoteArchived, ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.Get(ctx, f.orgA, first); got.Status != memory.NoteArchived || got.ArchivedAt == nil {
		t.Fatalf("archived = %+v", got)
	}
	if err := r.SetStatus(ctx, f.orgA, first, []memory.NoteStatus{memory.NoteActive}, memory.NoteArchived, ""); err != memory.ErrNoteNotFound {
		t.Fatalf("from a status it is not in = %v", err)
	}
	if err := r.SetStatus(ctx, f.orgA, first, []memory.NoteStatus{memory.NoteArchived}, memory.NoteActive, ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.Get(ctx, f.orgA, first); got.Status != memory.NoteActive || got.ArchivedAt != nil {
		t.Fatalf("restored = %+v", got)
	}

	// Restoring a map while another is active hits the one-active-map rule.
	m1 := mgmtNote(f.orgA, "Map one")
	m1.Kind, m1.RepositoryID = memory.NoteMap, f.repoA
	mapOne, err := r.Create(ctx, f.orgA, m1)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.SetStatus(ctx, f.orgA, mapOne, []memory.NoteStatus{memory.NoteActive}, memory.NoteArchived, ""); err != nil {
		t.Fatal(err)
	}
	m2 := mgmtNote(f.orgA, "Map two")
	m2.Kind, m2.RepositoryID = memory.NoteMap, f.repoA
	if _, err := r.Create(ctx, f.orgA, m2); err != nil {
		t.Fatal(err)
	}
	if err := failing(t, tx, func() error {
		return r.SetStatus(ctx, f.orgA, mapOne, []memory.NoteStatus{memory.NoteArchived}, memory.NoteActive, "")
	}); err != memory.ErrActiveMapExists {
		t.Fatalf("second active map = %v", err)
	}

	p := memory.OrgNote{
		OrganizationID: f.orgA, ProjectID: f.project, Kind: memory.NoteDirectiveProposal, Status: memory.NoteProposed,
		Origin: memory.OriginAgent, Title: "Draft PRs", Body: "Open a draft PR first.", ContentHash: "p",
		Tags:    []string{"directive:workflow"},
		Sources: []memory.NoteSource{{Kind: memory.SourceThread, RefID: "thread", Excerpt: "why"}},
	}
	pid, err := r.Create(ctx, f.orgA, p)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := r.CountProposed(ctx, f.orgA); err != nil || n != 1 {
		t.Fatalf("count = %d, %v", n, err)
	}
	if n, _ := r.CountProposed(ctx, f.orgB); n != 0 {
		t.Fatalf("org B count = %d", n)
	}
	if err := r.SetStatus(ctx, f.orgA, pid, []memory.NoteStatus{memory.NoteProposed}, memory.NoteArchived, f.account); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.Get(ctx, f.orgA, pid); got.ApprovedBy != f.account || got.Status != memory.NoteArchived {
		t.Fatalf("approved = %+v", got)
	}
	if err := r.Delete(ctx, f.orgA, pid); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.Get(ctx, f.orgA, pid); got != nil {
		t.Fatalf("deleted note still there: %+v", got)
	}
}
