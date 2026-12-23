//go:build integration

package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"naokiagents/services/jobmachine"
	"naokiagents/services/jobmachine/conformance"
	"naokiagents/services/jobmachine/postgres"
)

// These run against a real database, migrated to head, because what they
// check (atomic claims, fencing, mutual exclusion, caps across concurrent
// claimers) is what the SQL does under concurrency, which a mock cannot
// answer. Every test claims only its own kind, so rows of other tests or of
// a running service are never touched.
func integrationDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("JOBQUEUE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBQUEUE_TEST_DATABASE_URL is not set")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	// Same execution mode as the service (bootstrap/database/open.go).
	cfg.DefaultQueryExecMode = pgx.QueryExecModeCacheDescribe
	db := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func integrationQueue(t *testing.T) (*postgres.Queue, *sql.DB) {
	t.Helper()
	db := integrationDB(t)
	return postgres.New(db), db
}

// uniqueKind is a kind no other test or worker claims.
func uniqueKind(t *testing.T, db *sql.DB) jobmachine.Kind {
	t.Helper()
	var id string
	if err := db.QueryRow(`SELECT uuidv7()::text`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return jobmachine.Kind("TEST_" + id)
}

func newOrg(t *testing.T, db *sql.DB) string {
	t.Helper()
	var account, org string
	if err := db.QueryRow(`INSERT INTO idn_accounts (id,rid,name) VALUES (uuidv7(),uuidv7(),'jobqueue integration') RETURNING id`).Scan(&account); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO org_organizations (id,name,namespace,creator_account_id) VALUES (uuidv7(),'jobqueue integration','jq-'||uuidv7()::text,$1) RETURNING id`, account).Scan(&org); err != nil {
		t.Fatal(err)
	}
	return org
}

func enqueue(t *testing.T, r *postgres.Queue, kind jobmachine.Kind, org, lockKey string) jobmachine.Job {
	t.Helper()
	j := jobmachine.Job{Kind: kind, OrganizationID: org, LockKey: lockKey, Payload: []byte(`{}`), ClaimableAt: time.Now().Add(-time.Second)}
	j.Idempotency = fmt.Sprintf("%s:%s:%d", kind, lockKey, time.Now().UnixNano())
	got, err := r.Enqueue(context.Background(), j)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// The driver passes the same suite as every other driver.
func TestConformance(t *testing.T) {
	db := integrationDB(t)
	conformance.Run(t,
		func(t *testing.T) jobmachine.Queue { return postgres.New(db) },
		func(t *testing.T) string { return newOrg(t, db) },
	)
}

type row struct {
	status  string
	leaseID sql.NullString
	attempt int
}

func jobState(t *testing.T, db *sql.DB, id string) row {
	t.Helper()
	var r row
	if err := db.QueryRow(`SELECT status, lease_id::text, attempt FROM orc_jobs WHERE id = $1`, id).Scan(&r.status, &r.leaseID, &r.attempt); err != nil {
		t.Fatal(err)
	}
	return r
}

func logStatus(t *testing.T, db *sql.DB, id string) string {
	t.Helper()
	var s string
	if err := db.QueryRow(`SELECT status FROM orc_job_logs WHERE id = $1`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// The lease is the log: orc_jobs.lease_id is the id of the claim's RUNNING
// row in orc_job_logs.
func TestIntegration_LeaseIDIsTheLogID(t *testing.T) {
	r, db := integrationQueue(t)
	kind := uniqueKind(t, db)
	org := newOrg(t, db)
	enq := enqueue(t, r, kind, org, "")

	got, logEntry, err := r.Claim(context.Background(), "w-1", []jobmachine.Kind{kind})
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != enq.ID || got.LeaseID == "" || got.LeaseID != logEntry.ID {
		t.Fatalf("job = %+v, log = %+v; want the row RUNNING under the log's id", got, logEntry)
	}
	if st := jobState(t, db, enq.ID); st.leaseID.String != logEntry.ID || logStatus(t, db, logEntry.ID) != "RUNNING" {
		t.Fatalf("stored = %+v", st)
	}
}

// A stale lease leaves both the next attempt's row and its log alone; each
// attempt's log keeps its own outcome.
func TestIntegration_AStaleLeaseLeavesTheLogsAlone(t *testing.T) {
	r, db := integrationQueue(t)
	ctx := context.Background()
	kind := uniqueKind(t, db)
	enq := enqueue(t, r, kind, newOrg(t, db), "")

	_, zombie, err := r.Claim(ctx, "w-old", []jobmachine.Kind{kind})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Fail(ctx, zombie.Lease(), "stale", time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	_, current, err := r.Claim(ctx, "w-new", []jobmachine.Kind{kind})
	if err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"complete": r.Complete(ctx, zombie.Lease(), jobmachine.LogStatusSucceeded, "late", nil),
		"fail":     r.Fail(ctx, zombie.Lease(), "late", time.Now()),
		"snooze":   r.Snooze(ctx, zombie.Lease(), "late", time.Now()),
	} {
		if !errors.Is(err, jobmachine.ErrLeaseLost) {
			t.Fatalf("%s with the stale lease: err = %v, want ErrLeaseLost", name, err)
		}
	}
	if got := logStatus(t, db, current.ID); got != "RUNNING" {
		t.Fatalf("current log = %s, want RUNNING", got)
	}
	if got := logStatus(t, db, zombie.ID); got != "FAILED" {
		t.Fatalf("stale log = %s, want it left FAILED", got)
	}
	if err := r.Complete(ctx, current.Lease(), jobmachine.LogStatusSucceeded, "done", nil); err != nil {
		t.Fatal(err)
	}
	if st := jobState(t, db, enq.ID); st.status != "FINISHED" || logStatus(t, db, current.ID) != "SUCCEEDED" {
		t.Fatalf("after complete: job %+v, log %s", st, logStatus(t, db, current.ID))
	}
}

// A cancel closes the running claim's log as CANCELLED and the worker's own
// closing write leaves it so.
func TestIntegration_CancelClosesTheRunningLog(t *testing.T) {
	r, db := integrationQueue(t)
	ctx := context.Background()
	kind := uniqueKind(t, db)
	enq := enqueue(t, r, kind, newOrg(t, db), "")
	_, claim, err := r.Claim(ctx, "w-1", []jobmachine.Kind{kind})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Cancel(ctx, enq.ID); err != nil {
		t.Fatal(err)
	}
	if err := r.Complete(ctx, claim.Lease(), jobmachine.LogStatusSucceeded, "", nil); !errors.Is(err, jobmachine.ErrLeaseLost) {
		t.Fatalf("complete after cancel: err = %v, want ErrLeaseLost", err)
	}
	if got := logStatus(t, db, claim.ID); got != "CANCELLED" {
		t.Fatalf("log = %s, want CANCELLED", got)
	}
}

// A row claimed before leases existed (lease_id NULL) can still be closed
// and reclaimed, so the deploy does not strand what the old binary runs.
func TestIntegration_RowsClaimedBeforeLeasesStillClose(t *testing.T) {
	r, db := integrationQueue(t)
	ctx := context.Background()
	kind := uniqueKind(t, db)
	enq := enqueue(t, r, kind, newOrg(t, db), "")
	var logID string
	if _, err := db.Exec(`UPDATE orc_jobs SET status = 'RUNNING', last_activity_at = now() - interval '1 hour' WHERE id = $1`, enq.ID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`INSERT INTO orc_job_logs (job_id, organization_id, status, locked_by, attempt, started_at)
		VALUES ($1, $2, 'RUNNING', 'old-binary', 1, now()) RETURNING id`, enq.ID, enq.OrganizationID).Scan(&logID); err != nil {
		t.Fatal(err)
	}

	reclaimed, err := reclaimerFor(db, enq.ID, nil).ReclaimStaleRunning(ctx, time.Now().Add(-time.Minute), "reclaimed")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, j := range reclaimed {
		found = found || j.ID == enq.ID
	}
	if !found {
		t.Fatalf("reclaimed = %+v, want %s", reclaimed, enq.ID)
	}
	if st := jobState(t, db, enq.ID); st.status != "QUEUED" || st.attempt != 2 || logStatus(t, db, logID) != "FAILED" {
		t.Fatalf("after reclaim: job %+v, log %s", st, logStatus(t, db, logID))
	}
}

// onlyJob narrows the reclaimer to one job. ReclaimStaleRunning looks at every
// stale row, so without this a test run against a shared database would take
// jobs away from whoever is running them. beforeUpdate, when set, runs right
// before the statement that reclaims.
type onlyJob struct {
	*sql.DB
	jobID        string
	beforeUpdate func()
}

func (c onlyJob) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return c.DB.QueryContext(ctx, fmt.Sprintf("%s AND id = $%d", query, len(args)+1), append(args, c.jobID)...)
}

func (c onlyJob) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	if c.beforeUpdate != nil {
		c.beforeUpdate()
	}
	return c.DB.QueryRowContext(ctx, query, args...)
}

func reclaimerFor(db *sql.DB, jobID string, beforeUpdate func()) *postgres.Queue {
	return postgres.New(db, postgres.WithConn(func(context.Context) postgres.Querier {
		return onlyJob{DB: db, jobID: jobID, beforeUpdate: beforeUpdate}
	}))
}

// A job that shows activity after it was listed as stale keeps its worker.
func TestIntegration_ReclaimSparesAJobThatCameBack(t *testing.T) {
	r, db := integrationQueue(t)
	ctx := context.Background()
	kind := uniqueKind(t, db)
	enq := enqueue(t, r, kind, newOrg(t, db), "")
	if _, err := db.Exec(`UPDATE orc_jobs SET status = 'RUNNING', last_activity_at = now() - interval '1 hour' WHERE id = $1`, enq.ID); err != nil {
		t.Fatal(err)
	}
	touched := false
	racing := reclaimerFor(db, enq.ID, func() {
		touched = true
		if _, err := db.Exec(`UPDATE orc_jobs SET last_activity_at = now() WHERE id = $1`, enq.ID); err != nil {
			t.Error(err)
		}
	})
	reclaimed, err := racing.ReclaimStaleRunning(ctx, time.Now().Add(-time.Minute), "reclaimed")
	if err != nil {
		t.Fatal(err)
	}
	if !touched {
		t.Fatal("the job was never listed as stale, so the race did not happen")
	}
	if len(reclaimed) != 0 {
		t.Fatalf("reclaimed a job that had just reported activity: %+v", reclaimed)
	}
	if st := jobState(t, db, enq.ID); st.status != "RUNNING" {
		t.Fatalf("status = %s, want RUNNING", st.status)
	}
}

// The race the unique index closes, made deterministic: a claim that has
// not committed yet is invisible to a second claimer, which picks the other
// row under the same lock_key. Only the index stops that second claim; it
// waits for the first to commit and then reports ErrNoJob. The first claim
// joins the transaction through WithConn.
func TestIntegration_LockKeyHoldsAgainstAnUncommittedClaim(t *testing.T) {
	db := integrationDB(t)
	type txKey struct{}
	r := postgres.New(db, postgres.WithConn(func(ctx context.Context) postgres.Querier {
		if tx, ok := ctx.Value(txKey{}).(*sql.Tx); ok {
			return tx
		}
		return db
	}))
	ctx := context.Background()
	kind := uniqueKind(t, db)
	org := newOrg(t, db)
	key := "lock:" + string(kind)
	enqueue(t, r, kind, org, key)
	enqueue(t, r, kind, org, key)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, _, err := r.Claim(context.WithValue(ctx, txKey{}, tx), "w-first", []jobmachine.Kind{kind}); err != nil {
		t.Fatalf("first claim: %v", err)
	}

	second := make(chan error, 1)
	go func() {
		_, _, err := r.Claim(ctx, "w-second", []jobmachine.Kind{kind})
		second <- err
	}()
	// Without the index the second claim returns at once, holding the other
	// row; with it, it blocks on the index until the first commits.
	var secondErr error
	returned := false
	select {
	case secondErr = <-second:
		returned = true
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if !returned {
		select {
		case secondErr = <-second:
		case <-time.After(5 * time.Second):
			t.Fatal("second claim never returned")
		}
	}

	var running int
	if err := db.QueryRow(`SELECT COUNT(*) FROM orc_jobs WHERE kind = $1 AND status = 'RUNNING'`, string(kind)).Scan(&running); err != nil {
		t.Fatal(err)
	}
	if running != 1 || !errors.Is(secondErr, jobmachine.ErrNoJob) {
		t.Fatalf("running = %d, second claim err = %v; want one RUNNING and ErrNoJob", running, secondErr)
	}
}

// An enqueue made inside the caller's transaction (WithConn) is invisible
// outside it until commit and gone on rollback: the queue joins the caller's
// atomicity.
func TestIntegration_EnqueueJoinsTheCallersTransaction(t *testing.T) {
	db := integrationDB(t)
	type txKey struct{}
	r := postgres.New(db, postgres.WithConn(func(ctx context.Context) postgres.Querier {
		if tx, ok := ctx.Value(txKey{}).(*sql.Tx); ok {
			return tx
		}
		return db
	}))
	ctx := context.Background()
	kind := uniqueKind(t, db)
	org := newOrg(t, db)

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	inTx, err := r.Enqueue(context.WithValue(ctx, txKey{}, tx), jobmachine.Job{
		Kind: kind, OrganizationID: org, Idempotency: "tx:" + string(kind), ClaimableAt: time.Now().Add(-time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := r.GetByID(ctx, inTx.ID); err != nil || got != nil {
		t.Fatalf("outside the tx before commit: %v, %v; want it invisible", got, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if got, err := r.GetByID(ctx, inTx.ID); err != nil || got != nil {
		t.Fatalf("after rollback: %v, %v; want it gone", got, err)
	}
}
