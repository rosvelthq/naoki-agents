package postgresql_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/lib/pq"

	repo "naokiagents/service/adapters/repositories/usernoterepository/postgresql"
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

func mkAccount(t *testing.T, db *sql.DB, name string) string {
	t.Helper()
	var id string
	if err := db.QueryRow(`INSERT INTO idn_accounts (rid, name) VALUES (gen_random_uuid(), $1) RETURNING id`, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Exec(`DELETE FROM idn_accounts WHERE id = $1`, id) })
	return id
}

func TestRealDB_NotesAreScopedToTheirAccount(t *testing.T) {
	ctx := context.Background()
	db := realDB(t)
	r := repo.NewRepository(pg.New(db))
	a, b := mkAccount(t, db, "mem-usr-a"), mkAccount(t, db, "mem-usr-b")

	if err := r.UpsertProfile(ctx, a, memory.KeyAddress, "INFORMAL", memory.UserOriginAgent); err != nil {
		t.Fatal(err)
	}
	if err := r.UpsertProfile(ctx, a, memory.KeyAddress, "FORMAL", memory.UserOriginUser); err != nil {
		t.Fatal(err)
	}
	id, err := r.AddNote(ctx, a, "Call me Sir", memory.UserOriginUser)
	if err != nil {
		t.Fatal(err)
	}

	notes, err := r.List(ctx, a)
	if err != nil || len(notes) != 2 || notes[0].Key != memory.KeyAddress || notes[0].Body != "FORMAL" || notes[0].Origin != memory.UserOriginUser {
		t.Fatalf("A notes = %+v, %v", notes, err)
	}
	if notes, err := r.List(ctx, b); err != nil || len(notes) != 0 {
		t.Fatalf("B notes = %+v, %v", notes, err)
	}
	if err := r.DeleteNote(ctx, b, id); err != memory.ErrNoteNotFound {
		t.Fatalf("B delete = %v", err)
	}
	if err := r.DeleteNote(ctx, a, id); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < memory.FreeUserNotesMax; i++ {
		if _, err := r.AddNote(ctx, a, "note", memory.UserOriginUser); err != nil {
			t.Fatalf("note %d: %v", i, err)
		}
	}
	if _, err := r.AddNote(ctx, a, "one too many", memory.UserOriginUser); err != memory.ErrLimitReached {
		t.Fatalf("11th note = %v, want ErrLimitReached", err)
	}
	if err := r.UpsertProfile(ctx, a, memory.KeyLength, "HUGE", memory.UserOriginUser); err == nil {
		t.Fatal("invalid value accepted")
	}
	if err := r.DeleteProfile(ctx, b, memory.KeyAddress); err != nil {
		t.Fatal(err)
	}
	if notes, _ := r.List(ctx, a); len(notes) == 0 || notes[0].Key != memory.KeyAddress {
		t.Fatalf("B cleared A's address: %+v", notes)
	}
	if err := r.DeleteProfile(ctx, a, memory.KeyAddress); err != nil {
		t.Fatal(err)
	}
	if notes, _ := r.List(ctx, a); len(notes) == 0 || notes[0].Key != "" {
		t.Fatalf("address not cleared: %+v", notes)
	}
}
