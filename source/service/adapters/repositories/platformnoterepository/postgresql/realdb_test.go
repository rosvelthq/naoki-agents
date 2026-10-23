package postgresql_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"

	repo "naokiagents/service/adapters/repositories/platformnoterepository/postgresql"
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

func seed(key, title, body string, tags ...string) memory.PlatformNote {
	n := memory.PlatformNote{
		SourceKey: key, Kind: memory.PlatformRecipe, Visibility: memory.VisibilityPrivate,
		Audience: []string{"naokifile"}, Tags: tags, Title: title, Body: body,
	}
	n.ContentHash = n.ComputeHash()
	return n
}

func TestRealDB_SeedSyncIsIdempotentAndArchivesMissing(t *testing.T) {
	ctx := context.Background()
	db := realDB(t)
	t.Cleanup(func() { db.Exec(`DELETE FROM mem_plt_memories WHERE source_key LIKE 'test/%'`) })
	r := repo.NewRepository(pg.New(db))

	a, b := seed("test/a", "Vite bind host", "Bind vite to 0.0.0.0", "vite"), seed("test/b", "Rails hosts", "Allow hosts", "rails")
	sync := func(keep []string, notes ...memory.PlatformNote) (changed, archived int) {
		t.Helper()
		ok, err := r.WithSeedLock(ctx, func(ctx context.Context) error {
			for _, n := range notes {
				c, err := r.UpsertBySourceKey(ctx, n)
				if err != nil {
					return err
				}
				if c {
					changed++
				}
			}
			var err error
			archived, err = r.ArchiveMissing(ctx, keep)
			return err
		})
		if err != nil || !ok {
			t.Fatalf("sync ok=%v err=%v", ok, err)
		}
		return
	}
	// Other test rows may exist; keep them out of the count by keeping all keys but ours.
	var others []string
	rows, _ := db.Query(`SELECT source_key FROM mem_plt_memories WHERE source_key NOT LIKE 'test/%' AND status='ACTIVE'`)
	for rows.Next() {
		var k string
		rows.Scan(&k)
		others = append(others, k)
	}
	rows.Close()

	keep := append([]string{"test/a", "test/b"}, others...)
	if c, ar := sync(keep, a, b); c != 2 || ar != 0 {
		t.Fatalf("first sync changed=%d archived=%d", c, ar)
	}
	if c, ar := sync(keep, a, b); c != 0 || ar != 0 {
		t.Fatalf("second sync should be a no-op, changed=%d archived=%d", c, ar)
	}
	if refs, err := r.ListIndex(ctx, "naokifile", []string{"vite", "rails"}); err != nil || len(refs) != 2 || refs[0].Title != a.Title || refs[1].Title != b.Title {
		t.Fatalf("index must follow source keys, not titles: %v, %v", refs, err)
	}

	refs, err := r.Search(ctx, "vite", nil, 5)
	if err != nil || len(refs) != 1 || refs[0].Title != "Vite bind host" {
		t.Fatalf("search = %v, %v", refs, err)
	}
	if refs, _ := r.ListIndex(ctx, "naokifile", []string{"rails"}); len(refs) != 1 {
		t.Fatalf("index by tag = %v", refs)
	}
	if refs, _ := r.ListIndex(ctx, "assistant", []string{"vite", "rails"}); len(refs) != 0 {
		t.Fatalf("audience filter leaked: %v", refs)
	}

	keep = append([]string{"test/a"}, others...)
	if c, ar := sync(keep, a); c != 0 || ar != 1 {
		t.Fatalf("after removing b changed=%d archived=%d", c, ar)
	}
	if refs, _ := r.Search(ctx, "rails", nil, 5); len(refs) != 0 {
		t.Fatalf("archived note still found: %v", refs)
	}
	// Coming back restores it.
	if c, _ := sync(append(keep, "test/b"), a, b); c != 1 {
		t.Fatalf("restore changed=%d", c)
	}
	if refs, _ := r.Search(ctx, "rails", nil, 5); len(refs) != 1 {
		t.Fatalf("restored note not found: %v", refs)
	}
}

func TestRealDB_SeedLockIsExclusive(t *testing.T) {
	ctx := context.Background()
	db := realDB(t)
	r := repo.NewRepository(pg.New(db))
	inner := false
	ok, err := r.WithSeedLock(ctx, func(ctx context.Context) error {
		got, err := r.WithSeedLock(ctx, func(context.Context) error { inner = true; return nil })
		if err != nil || got {
			t.Errorf("second holder acquired=%v err=%v", got, err)
		}
		return nil
	})
	if err != nil || !ok || inner {
		t.Fatalf("outer ok=%v err=%v inner ran=%v", ok, err, inner)
	}
}
