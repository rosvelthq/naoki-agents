package postgresql_test

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	repo "naokiagents/service/adapters/repositories/memorymaintenance/postgresql"
	"naokiagents/service/core/domain/memory"
	pg "naokiagents/service/infrastructure/postgresql"
)

const runsTitle = "How this repository runs"

// promotionTx runs a test inside a transaction that is always rolled back, so
// nothing it writes outlives it. The repository sees the transaction through ctx.
func promotionTx(t *testing.T) (context.Context, *sql.Tx, *repo.Repository) {
	t.Helper()
	db := maintenanceDB(t)
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	return pg.WithTx(context.Background(), tx), tx, repo.NewRepository(pg.New(db))
}

// unique keeps this run's tags and names apart from rows other runs committed.
func unique(s string) string { return fmt.Sprintf("%s-%d", s, time.Now().UnixNano()) }

type fixture struct {
	t  *testing.T
	tx *sql.Tx
}

func (f fixture) org(name string) string {
	f.t.Helper()
	var account, org string
	if err := f.tx.QueryRow(`INSERT INTO idn_accounts (rid, name) VALUES (gen_random_uuid(), $1) RETURNING id`, name).Scan(&account); err != nil {
		f.t.Fatal(err)
	}
	if err := f.tx.QueryRow(`INSERT INTO org_organizations (name, namespace, creator_account_id) VALUES ($1, $2, $3) RETURNING id`,
		name, strings.ToLower(name)+"-ns", account).Scan(&org); err != nil {
		f.t.Fatal(err)
	}
	return org
}

func (f fixture) repository(fullName string) string {
	f.t.Helper()
	var inst, id string
	if err := f.tx.QueryRow(`INSERT INTO vcs_installations (provider, installation_rid, account_rid, account_login, account_type)
		VALUES ('GITHUB', gen_random_uuid()::text, 1, 'owner', 'Organization') RETURNING id`).Scan(&inst); err != nil {
		f.t.Fatal(err)
	}
	if err := f.tx.QueryRow(`INSERT INTO vcs_repositories (installation_id, repository_rid, full_name) VALUES ($1, 1, $2) RETURNING id`,
		inst, fullName).Scan(&id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

type lessonRow struct {
	org, repository, title, origin, status string
	helpful, harmful                       int
	tags                                   []string
	body                                   string
}

func (f fixture) lesson(l lessonRow) {
	f.t.Helper()
	if l.title == "" {
		l.title = runsTitle
	}
	if l.origin == "" {
		l.origin = "AGENT"
	}
	if l.status == "" {
		l.status = "ACTIVE"
	}
	var repository any
	if l.repository != "" {
		repository = l.repository
	}
	_, err := f.tx.Exec(`INSERT INTO mem_org_memories (organization_id, repository_id, kind, status, tags, title, body, origin,
			content_hash, helpful, harmful, archived_at)
		VALUES ($1, $2, 'LESSON', $3, $4, $5, $6, $7, gen_random_uuid()::text, $8, $9,
			CASE WHEN $3 = 'ARCHIVED' THEN now() END)`,
		l.org, repository, l.status, "{"+strings.Join(l.tags, ",")+"}", l.title, l.body, l.origin, l.helpful, l.harmful)
	if err != nil {
		f.t.Fatal(err)
	}
}

func candidatesFor(t *testing.T, ctx context.Context, r *repo.Repository, tag string) []memory.PromotionCandidate {
	t.Helper()
	all, err := r.PromotionCandidates(ctx, runsTitle, 1000)
	if err != nil {
		t.Fatal(err)
	}
	var out []memory.PromotionCandidate
	for _, c := range all {
		if slices.Contains(c.Tags, tag) {
			out = append(out, c)
		}
	}
	return out
}

func TestRealDB_PromotionCandidatesGroupBySortedTagSet(t *testing.T) {
	ctx, tx, r := promotionTx(t)
	f := fixture{t, tx}
	stack := unique("stk")
	a, b, c := f.org(unique("OrgA")), f.org(unique("OrgB")), f.org(unique("OrgC"))
	ra, rb := f.repository("owner-a/"+unique("shop")), f.repository("owner-b/"+unique("site"))

	// Same tag set written in different orders and with a duplicate: one group.
	f.lesson(lessonRow{org: a, repository: ra, helpful: 2, tags: []string{stack, "node"}, body: "A body"})
	f.lesson(lessonRow{org: b, repository: rb, helpful: 5, tags: []string{"node", stack, "node"}, body: "B body"})
	f.lesson(lessonRow{org: b, helpful: 3, tags: []string{"node", stack}, body: "B second"})
	// Excluded by the thresholds and filters.
	f.lesson(lessonRow{org: c, helpful: 1, tags: []string{stack, "node"}, body: "not helpful enough"})
	f.lesson(lessonRow{org: c, helpful: 9, harmful: 1, tags: []string{stack, "node"}, body: "harmful"})
	f.lesson(lessonRow{org: c, helpful: 9, origin: "HUMAN", tags: []string{stack, "node"}, body: "human"})
	f.lesson(lessonRow{org: c, helpful: 9, title: "What did not work here", tags: []string{stack, "node"}, body: "failure"})
	f.lesson(lessonRow{org: c, helpful: 9, status: "ARCHIVED", tags: []string{stack, "node"}, body: "archived"})

	got := candidatesFor(t, ctx, r, stack)
	if len(got) != 1 {
		t.Fatalf("groups = %+v", got)
	}
	g := got[0]
	want := []string{"node", stack}
	sort.Strings(want)
	if !slices.Equal(g.Tags, want) {
		t.Fatalf("tags = %v, want %v", g.Tags, want)
	}
	if g.Evidence != (memory.PromotionEvidence{Orgs: 2, Repositories: 2, Helpful: 10}) {
		t.Fatalf("evidence = %+v", g.Evidence)
	}
	if !slices.Equal(g.Bodies, []string{"B body", "B second", "A body"}) {
		t.Fatalf("bodies = %v", g.Bodies)
	}
	for _, name := range []string{"owner-a/", "owner-b/", "OrgA-", "orga-", "OrgB-"} {
		if !slices.ContainsFunc(g.SourceNames, func(s string) bool { return strings.HasPrefix(s, name) }) {
			t.Fatalf("source names %v miss %q", g.SourceNames, name)
		}
	}
	if slices.ContainsFunc(g.SourceNames, func(s string) bool { return strings.HasPrefix(s, "OrgC-") }) {
		t.Fatalf("excluded org leaked into source names: %v", g.SourceNames)
	}
}

func TestRealDB_PromotionCandidatesNeedTwoOrganizations(t *testing.T) {
	ctx, tx, r := promotionTx(t)
	f := fixture{t, tx}
	stack := unique("solo")
	a := f.org(unique("Solo"))
	// Many repositories and lessons, one organization: not a candidate.
	for i := 0; i < 3; i++ {
		f.lesson(lessonRow{org: a, repository: f.repository(fmt.Sprintf("solo/r%d", i)), helpful: 9, tags: []string{stack}, body: fmt.Sprintf("b%d", i)})
	}
	if got := candidatesFor(t, ctx, r, stack); len(got) != 0 {
		t.Fatalf("one-org group returned: %+v", got)
	}
	// A different tag set in another org is a different group.
	f.lesson(lessonRow{org: f.org(unique("Other")), helpful: 9, tags: []string{stack, "extra"}, body: "x"})
	if got := candidatesFor(t, ctx, r, stack); len(got) != 0 {
		t.Fatalf("different tag sets merged: %+v", got)
	}
}

func TestRealDB_PromotionCandidatesKeepFiveBodies(t *testing.T) {
	ctx, tx, r := promotionTx(t)
	f := fixture{t, tx}
	stack := unique("many")
	a, b := f.org(unique("ManyA")), f.org(unique("ManyB"))
	for i := 0; i < 7; i++ {
		org := a
		if i%2 == 1 {
			org = b
		}
		f.lesson(lessonRow{org: org, helpful: 2 + i, tags: []string{stack}, body: fmt.Sprintf("body %d", i)})
	}
	got := candidatesFor(t, ctx, r, stack)
	if len(got) != 1 || len(got[0].Bodies) != 5 || got[0].Bodies[0] != "body 6" {
		t.Fatalf("got %+v", got)
	}
}

func TestRealDB_ProposalLifecycle(t *testing.T) {
	ctx, tx, r := promotionTx(t)
	stack := unique("prop")
	tags := []string{stack, "node"}
	key := memory.ProposalSourceKey(tags)

	blocked, err := r.ProposalBlocked(ctx, key, tags)
	if err != nil || blocked {
		t.Fatalf("fresh key blocked=%v err=%v", blocked, err)
	}
	n := memory.PlatformNote{
		SourceKey: key, Kind: memory.PlatformRecipe, Visibility: memory.VisibilityPrivate,
		Audience: []string{"naokifile"}, Tags: memory.NormalizeTagSet(tags),
		Title: "Run it generically", Body: "Bind to 0.0.0.0.",
	}
	ev := memory.PromotionEvidence{Orgs: 3, Repositories: 4, Helpful: 11}
	if ok, err := r.InsertProposal(ctx, n, ev); err != nil || !ok {
		t.Fatalf("insert ok=%v err=%v", ok, err)
	}
	if ok, err := r.InsertProposal(ctx, n, ev); err != nil || ok {
		t.Fatalf("second insert ok=%v err=%v", ok, err)
	}
	if blocked, _ := r.ProposalBlocked(ctx, key, tags); !blocked {
		t.Fatal("existing key not blocked")
	}
	list, err := r.ListProposals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(list, func(p memory.PlatformProposal) bool { return p.Note.SourceKey == key })
	if i < 0 || list[i].Evidence != ev || list[i].Note.Status != memory.PlatformProposed || list[i].Note.Title != n.Title {
		t.Fatalf("listed = %+v", list)
	}
	var status, evidence string
	if err := tx.QueryRow(`SELECT status, evidence::text FROM mem_plt_memories WHERE source_key = $1`, key).Scan(&status, &evidence); err != nil {
		t.Fatal(err)
	}
	if status != "PROPOSED" || strings.Contains(evidence, "-") || !strings.Contains(evidence, `"orgs": 3`) {
		t.Fatalf("stored status=%s evidence=%s", status, evidence)
	}

	// An ACTIVE seed with the same tag set (any order) blocks a new key too.
	other := unique("seeded")
	if _, err := tx.Exec(`INSERT INTO mem_plt_memories (source_key, kind, tags, title, body, content_hash)
		VALUES ($1, 'RECIPE', $2, 'Seeded recipe', 'body', 'h')`, "platform/"+other+".md", "{node,"+other+"}"); err != nil {
		t.Fatal(err)
	}
	seededTags := []string{other, "node"}
	if blocked, _ := r.ProposalBlocked(ctx, memory.ProposalSourceKey(seededTags), seededTags); !blocked {
		t.Fatal("active seed with the same tag set did not block")
	}
	if blocked, _ := r.ProposalBlocked(ctx, memory.ProposalSourceKey([]string{other}), []string{other}); blocked {
		t.Fatal("a subset of a seed's tags is a different tag set")
	}

	bad := n
	bad.SourceKey = "platform/x.md"
	if _, err := r.InsertProposal(ctx, bad, ev); err == nil {
		t.Fatal("a non-proposal key was accepted")
	}
}
