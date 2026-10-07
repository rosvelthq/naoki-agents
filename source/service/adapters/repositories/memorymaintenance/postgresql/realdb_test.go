package postgresql_test

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"

	repo "naokiagents/service/adapters/repositories/memorymaintenance/postgresql"
	pg "naokiagents/service/infrastructure/postgresql"
)

// The maintenance statements run against a migration-applied scratch database.
// MEM_TEST_DATABASE_URL is intentionally opt-in for local and CI environments.
func maintenanceDB(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("MEM_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("MEM_TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func maintenanceOrg(t *testing.T, db *sql.DB, name string) string {
	t.Helper()
	var account, org string
	if err := db.QueryRow(`INSERT INTO idn_accounts (rid,name) VALUES (gen_random_uuid(),$1) RETURNING id`, name).Scan(&account); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO org_organizations (name,namespace,creator_account_id) VALUES ($1,$1,$2) RETURNING id`, name, account).Scan(&org); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`DELETE FROM org_organizations WHERE id=$1`, org)
		_, _ = db.Exec(`DELETE FROM idn_accounts WHERE id=$1`, account)
	})
	return org
}

func TestRealDB_MaintenanceRules(t *testing.T) {
	ctx := context.Background()
	db := maintenanceDB(t)
	r := repo.NewRepository(pg.New(db))
	org := maintenanceOrg(t, db, "mem-maintenance")
	insert := func(kind, status string, harmful, helpful int, old bool) string {
		var id string
		q := `INSERT INTO mem_org_memories (organization_id,kind,status,title,body,origin,content_hash,harmful,helpful,archived_at,created_at,updated_at) VALUES ($1,$2,$3,'Memory note','body','AGENT',gen_random_uuid()::text,$4,$5,NULL,CASE WHEN $6 THEN now()-interval '91 days' ELSE now() END,CASE WHEN $6 THEN now()-interval '91 days' ELSE now() END) RETURNING id`
		if err := db.QueryRow(q, org, kind, status, harmful, helpful, old).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	unused := insert("LESSON", "ACTIVE", 0, 0, false)
	if _, err := db.Exec(`UPDATE mem_org_memories SET created_at=now()-interval '91 days' WHERE id=$1`, unused); err != nil {
		t.Fatal(err)
	}
	_ = insert("FACT", "ACTIVE", 3, 1, false)
	rejected := insert("FACT", "REJECTED", 0, 0, true)
	if n, err := r.ArchiveUnused(ctx, time.Now().Add(-90*24*time.Hour), 10); err != nil || n != 1 {
		t.Fatalf("unused n=%d err=%v", n, err)
	}
	if n, err := r.ArchiveHarmful(ctx, 10); err != nil || n != 1 {
		t.Fatalf("harmful n=%d err=%v", n, err)
	}
	if n, err := r.DeleteArchived(ctx, time.Now().Add(-90*24*time.Hour), 10); err != nil || n < 1 {
		t.Fatalf("delete n=%d err=%v", n, err)
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM mem_org_memories WHERE id=$1`, rejected).Scan(&count); err != nil || count != 0 {
		t.Fatalf("rejected count=%d err=%v", count, err)
	}
}
