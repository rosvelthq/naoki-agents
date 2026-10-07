package postgresql_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	repo "naokiagents/service/adapters/repositories/platformnoterepository/postgresql"
	"naokiagents/service/core/domain/memory"
	pg "naokiagents/service/infrastructure/postgresql"
)

// A PROPOSED platform note waits for review: no reader returns it, the
// seeder's archive pass leaves it alone, and a seed with its key promotes it.
// Everything runs in one transaction that is rolled back.
func TestRealDB_ProposedNotesAreInvisibleUntilSeeded(t *testing.T) {
	db := realDB(t)
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	ctx := pg.WithTx(context.Background(), tx)
	r := repo.NewRepository(pg.New(db))

	word := fmt.Sprintf("zorblax%d", time.Now().UnixNano())
	tags := []string{word, "node"}
	key := memory.ProposalSourceKey(tags)
	var id string
	if err := tx.QueryRow(`INSERT INTO mem_plt_memories (source_key, kind, audience, tags, title, body, status, content_hash, evidence)
		VALUES ($1, 'RECIPE', '{naokifile}', $2, 'Proposed recipe', $3, 'PROPOSED', 'old', '{"orgs": 2, "repositories": 3, "helpful": 7}')
		RETURNING id`, key, "{node,"+word+"}", "Run it with "+word).Scan(&id); err != nil {
		t.Fatal(err)
	}

	if refs, err := r.ListIndex(ctx, "naokifile", []string{word}); err != nil || len(refs) != 0 {
		t.Fatalf("ListIndex returned a proposal: %v %v", refs, err)
	}
	if refs, err := r.ListIndex(ctx, "", nil); err != nil {
		t.Fatal(err)
	} else {
		for _, ref := range refs {
			if ref.ID == id {
				t.Fatal("unfiltered ListIndex returned a proposal")
			}
		}
	}
	if refs, err := r.Search(ctx, word, nil, 10); err != nil || len(refs) != 0 {
		t.Fatalf("Search returned a proposal: %v %v", refs, err)
	}
	if n, err := r.Get(ctx, id); err != nil || n != nil {
		t.Fatalf("Get returned a proposal: %+v %v", n, err)
	}

	// The archive pass keeps only the shipped keys; the proposal is not one.
	if _, err := r.ArchiveMissing(ctx, []string{"platform/none.md"}); err != nil {
		t.Fatal(err)
	}
	var status, evidence string
	if err := tx.QueryRow(`SELECT status, evidence::text FROM mem_plt_memories WHERE id = $1`, id).Scan(&status, &evidence); err != nil {
		t.Fatal(err)
	}
	if status != "PROPOSED" {
		t.Fatalf("archive pass touched the proposal: %s", status)
	}

	// Merging the seed file: the same key upserts the same row ACTIVE.
	seed := memory.PlatformNote{
		SourceKey: key, Kind: memory.PlatformRecipe, Visibility: memory.VisibilityPrivate,
		Audience: []string{"naokifile"}, Tags: memory.NormalizeTagSet(tags),
		Title: "Reviewed recipe", Body: "Run it with " + word + ", reviewed.",
	}
	seed.ContentHash = seed.ComputeHash()
	changed, err := r.UpsertBySourceKey(ctx, seed)
	if err != nil || !changed {
		t.Fatalf("upsert changed=%v err=%v", changed, err)
	}
	var gotID, gotEvidence string
	if err := tx.QueryRow(`SELECT id, status, evidence::text FROM mem_plt_memories WHERE source_key = $1`, key).Scan(&gotID, &status, &gotEvidence); err != nil {
		t.Fatal(err)
	}
	if gotID != id || status != "ACTIVE" || gotEvidence != evidence {
		t.Fatalf("after seed id=%s (want %s) status=%s evidence=%s (want %s)", gotID, id, status, gotEvidence, evidence)
	}
	if n, err := r.Get(ctx, id); err != nil || n == nil || n.Title != "Reviewed recipe" {
		t.Fatalf("promoted note not readable: %+v %v", n, err)
	}

	// Unchanged proposal content also flips: status alone makes the row stale.
	key2 := memory.ProposalSourceKey([]string{word})
	same := seed
	same.SourceKey, same.Tags = key2, []string{word}
	same.ContentHash = same.ComputeHash()
	if _, err := tx.Exec(`INSERT INTO mem_plt_memories (source_key, kind, audience, tags, title, body, status, content_hash)
		VALUES ($1, 'RECIPE', '{naokifile}', $2, $3, $4, 'PROPOSED', $5)`,
		key2, "{"+word+"}", same.Title, same.Body, same.ContentHash); err != nil {
		t.Fatal(err)
	}
	if changed, err := r.UpsertBySourceKey(ctx, same); err != nil || !changed {
		t.Fatalf("same-content upsert changed=%v err=%v", changed, err)
	}
	if err := tx.QueryRow(`SELECT status FROM mem_plt_memories WHERE source_key = $1`, key2).Scan(&status); err != nil || status != "ACTIVE" {
		t.Fatalf("same-content proposal status=%s err=%v", status, err)
	}
}
