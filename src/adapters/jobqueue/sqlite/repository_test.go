package sqlite

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"naokiagents/core/domain/job"
	infra "naokiagents/infrastructure/sqlite"

	_ "modernc.org/sqlite"
)

// seedParentRows creates the minimum parent data (account, project, isstracker, issues)
// so that job foreign keys are satisfied.
func seedParentRows(t *testing.T, db *sql.DB, issueIDs ...string) {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339Nano)

	// Account
	db.Exec(`INSERT INTO accounts (id, name, email, created_at, updated_at) VALUES ('acct-1', 'test', 'test@test.com', ?, ?)`, now, now)
	// Project
	db.Exec(`INSERT INTO projects (id, account_id, name, base_branch, created_at, updated_at) VALUES ('proj-1', 'acct-1', 'test-project', 'main', ?, ?)`, now, now)
	// Issue tracker
	db.Exec(`INSERT INTO isstrackers (id, project_id, adapter, dashboard_id, created_at, updated_at) VALUES ('tracker-1', 'proj-1', 'notion', 'db-1', ?, ?)`, now, now)
	// Issues
	for _, id := range issueIDs {
		db.Exec(`INSERT INTO issues (id, isstracker_id, external_id, title, status, synced_at, created_at, updated_at) VALUES (?, 'tracker-1', ?, 'Test Issue', 'todo', ?, ?, ?)`, id, id, now, now, now)
	}
}

func setupTestDB(t *testing.T) *Repository {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		t.Fatalf("pragma: %v", err)
	}
	if err := infra.Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return New(db)
}

func newTestJob(id, issueID string, priority int) *job.Job {
	return job.NewWithProject(id, issueID, "proj-1", priority)
}

func TestEnqueueAndGetByID(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedParentRows(t, repo.db, "issue-1")

	j := newTestJob("job-1", "issue-1", 5)
	if err := repo.Enqueue(ctx, j); err != nil {
		t.Fatalf("enqueue: %v", err)
	}

	got, err := repo.GetByID(ctx, "job-1")
	if err != nil {
		t.Fatalf("get by id: %v", err)
	}
	if got == nil {
		t.Fatal("expected job, got nil")
	}
	if got.IssueID != "issue-1" {
		t.Errorf("issue id = %q, want %q", got.IssueID, "issue-1")
	}
	if got.Priority != 5 {
		t.Errorf("priority = %d, want 5", got.Priority)
	}
	if got.Status != job.StatusPending {
		t.Errorf("status = %q, want %q", got.Status, job.StatusPending)
	}
	if got.ProjectID != "proj-1" {
		t.Errorf("project_id = %q, want %q", got.ProjectID, "proj-1")
	}
}

func TestDequeuePriorityOrdering(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedParentRows(t, repo.db, "issue-1", "issue-2")

	low := newTestJob("job-low", "issue-1", 1)
	high := newTestJob("job-high", "issue-2", 10)

	repo.Enqueue(ctx, low)
	repo.Enqueue(ctx, high)

	got, err := repo.Dequeue(ctx)
	if err != nil {
		t.Fatalf("dequeue: %v", err)
	}
	if got.ID != "job-high" {
		t.Errorf("dequeued %q, want job-high (highest priority first)", got.ID)
	}
	if got.Status != job.StatusRunning {
		t.Errorf("status = %q, want running", got.Status)
	}
}

func TestDequeueEmptyQueue(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()

	got, err := repo.Dequeue(ctx)
	if err != nil {
		t.Fatalf("dequeue: %v", err)
	}
	if got != nil {
		t.Errorf("expected nil on empty queue, got %+v", got)
	}
}

func TestDequeueAtomicClaim(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedParentRows(t, repo.db, "issue-1")

	repo.Enqueue(ctx, newTestJob("job-1", "issue-1", 5))

	first, _ := repo.Dequeue(ctx)
	second, _ := repo.Dequeue(ctx)

	if first == nil {
		t.Fatal("first dequeue should return job")
	}
	if second != nil {
		t.Error("second dequeue should return nil (job already claimed)")
	}
}

func TestUpdateWithCheckpoint(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedParentRows(t, repo.db, "issue-1")

	j := newTestJob("job-1", "issue-1", 5)
	repo.Enqueue(ctx, j)

	j.Status = job.StatusRunning
	now := time.Now()
	j.StartedAt = &now
	j.TokensUsed = 100
	j.SetCheckpoint(job.Checkpoint{
		Phase:        job.PhaseIngestion,
		PlanSnapshot: "some plan",
		KeyDecisions: []string{"decision-1"},
		Timestamp:    time.Now(),
	})

	if err := repo.Update(ctx, j); err != nil {
		t.Fatalf("update: %v", err)
	}

	got, err := repo.GetByID(ctx, "job-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.TokensUsed != 100 {
		t.Errorf("tokens = %d, want 100", got.TokensUsed)
	}
	if got.Checkpoint == nil {
		t.Fatal("expected checkpoint")
	}
	if got.Checkpoint.PlanSnapshot != "some plan" {
		t.Errorf("plan = %q, want %q", got.Checkpoint.PlanSnapshot, "some plan")
	}
}

func TestGetByIssueIDActiveOnly(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedParentRows(t, repo.db, "issue-1")

	j := newTestJob("job-1", "issue-1", 5)
	repo.Enqueue(ctx, j)

	got, _ := repo.GetByIssueID(ctx, "issue-1")
	if got == nil {
		t.Fatal("expected active job")
	}

	// Complete the job so it's no longer active.
	j.Status = job.StatusRunning
	now := time.Now()
	j.StartedAt = &now
	repo.Update(ctx, j)
	j.Status = job.StatusCompleted
	j.CompletedAt = &now
	repo.Update(ctx, j)

	got, _ = repo.GetByIssueID(ctx, "issue-1")
	if got != nil {
		t.Error("expected nil for completed job")
	}
}

func TestListActive(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedParentRows(t, repo.db, "issue-1", "issue-2")

	repo.Enqueue(ctx, newTestJob("job-1", "issue-1", 5))
	repo.Enqueue(ctx, newTestJob("job-2", "issue-2", 3))

	// Complete job-1.
	j1, _ := repo.GetByID(ctx, "job-1")
	j1.Status = job.StatusCompleted
	now := time.Now()
	j1.CompletedAt = &now
	repo.Update(ctx, j1)

	active, err := repo.ListActive(ctx)
	if err != nil {
		t.Fatalf("list active: %v", err)
	}
	if len(active) != 1 {
		t.Fatalf("expected 1 active job, got %d", len(active))
	}
	if active[0].ID != "job-2" {
		t.Errorf("active job = %q, want job-2", active[0].ID)
	}
}

func TestDuplicateActiveIssueConstraint(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedParentRows(t, repo.db, "issue-1")

	repo.Enqueue(ctx, newTestJob("job-1", "issue-1", 5))
	err := repo.Enqueue(ctx, newTestJob("job-2", "issue-1", 3))
	if err == nil {
		t.Error("expected error for duplicate active issue")
	}
}

func TestSubJobsShareIssueID(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedParentRows(t, repo.db, "issue-1")

	parent := newTestJob("parent-1", "issue-1", 5)
	if err := repo.Enqueue(ctx, parent); err != nil {
		t.Fatalf("enqueue parent: %v", err)
	}

	// Complete parent so it no longer holds the active-issue slot.
	parent.Status = job.StatusRunning
	now := time.Now()
	parent.StartedAt = &now
	repo.Update(ctx, parent)
	parent.Status = job.StatusCompleted
	parent.CompletedAt = &now
	repo.Update(ctx, parent)

	// Enqueue two sub-jobs for the same issue — should not violate the unique constraint.
	sub1 := job.NewSubJob("sub-1", "issue-1", "proj-1", "parent-1", "repo-a", 5)
	if err := repo.Enqueue(ctx, sub1); err != nil {
		t.Fatalf("enqueue sub-1: %v", err)
	}
	sub2 := job.NewSubJob("sub-2", "issue-1", "proj-1", "parent-1", "repo-b", 5)
	if err := repo.Enqueue(ctx, sub2); err != nil {
		t.Fatalf("enqueue sub-2: %v", err)
	}

	subs, err := repo.ListSubJobs(ctx, "parent-1")
	if err != nil {
		t.Fatalf("list sub-jobs: %v", err)
	}
	if len(subs) != 2 {
		t.Fatalf("expected 2 sub-jobs, got %d", len(subs))
	}
}

func TestListByIssueID(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedParentRows(t, repo.db, "issue-1")

	// Enqueue, complete, then enqueue again (N jobs per issue)
	j1 := newTestJob("job-1", "issue-1", 5)
	repo.Enqueue(ctx, j1)
	j1.Status = job.StatusCompleted
	now := time.Now()
	j1.CompletedAt = &now
	repo.Update(ctx, j1)

	j2 := newTestJob("job-2", "issue-1", 3)
	repo.Enqueue(ctx, j2)

	jobs, err := repo.ListByIssueID(ctx, "issue-1")
	if err != nil {
		t.Fatalf("list by issue: %v", err)
	}
	if len(jobs) != 2 {
		t.Fatalf("expected 2 jobs, got %d", len(jobs))
	}
}

func TestHeartbeat(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedParentRows(t, repo.db, "issue-1")

	repo.Enqueue(ctx, newTestJob("job-1", "issue-1", 5))
	repo.Dequeue(ctx)

	if err := repo.Heartbeat(ctx, "job-1"); err != nil {
		t.Fatalf("heartbeat: %v", err)
	}

	// Heartbeat on non-running job should fail.
	if err := repo.Heartbeat(ctx, "nonexistent"); err == nil {
		t.Error("expected error for non-running job heartbeat")
	}
}

func TestReclaimStale(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedParentRows(t, repo.db, "issue-1")

	repo.Enqueue(ctx, newTestJob("job-1", "issue-1", 5))
	repo.Dequeue(ctx)

	// Set locked_at to the past using the same format as datetime('now').
	past := time.Now().UTC().Add(-1 * time.Hour).Format("2006-01-02 15:04:05")
	repo.db.ExecContext(ctx, "UPDATE jobs SET locked_by = 'w1', locked_at = ? WHERE id = 'job-1'", past)

	ids, err := repo.ReclaimStale(ctx, 30*time.Minute)
	if err != nil {
		t.Fatalf("reclaim: %v", err)
	}
	if len(ids) != 1 {
		t.Errorf("reclaimed %d, want 1", len(ids))
	}
	if len(ids) > 0 && ids[0] != "job-1" {
		t.Errorf("reclaimed ID = %q, want job-1", ids[0])
	}

	got, _ := repo.GetByID(ctx, "job-1")
	if got.Status != job.StatusPending {
		t.Errorf("status = %q, want pending", got.Status)
	}
}

func TestCheckpointUpsert(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedParentRows(t, repo.db, "issue-1")

	repo.Enqueue(ctx, newTestJob("job-1", "issue-1", 5))

	cp := job.Checkpoint{
		Phase:        job.PhaseIngestion,
		PlanSnapshot: "v1",
		Timestamp:    time.Now(),
	}
	repo.SaveCheckpoint(ctx, "job-1", cp)

	cp.PlanSnapshot = "v2"
	cp.Timestamp = time.Now()
	repo.SaveCheckpoint(ctx, "job-1", cp)

	loaded, err := repo.LoadCheckpoint(ctx, "job-1", job.PhaseIngestion)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.PlanSnapshot != "v2" {
		t.Errorf("plan = %q, want v2", loaded.PlanSnapshot)
	}
}

func TestLoadLatestCheckpoint(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedParentRows(t, repo.db, "issue-1")

	repo.Enqueue(ctx, newTestJob("job-1", "issue-1", 5))

	t1 := time.Now().UTC()
	repo.SaveCheckpoint(ctx, "job-1", job.Checkpoint{
		Phase:        job.PhaseIngestion,
		PlanSnapshot: "first",
		Timestamp:    t1,
	})
	repo.SaveCheckpoint(ctx, "job-1", job.Checkpoint{
		Phase:        job.PhaseExploration,
		PlanSnapshot: "second",
		Timestamp:    t1.Add(time.Second),
	})

	latest, err := repo.LoadLatestCheckpoint(ctx, "job-1")
	if err != nil {
		t.Fatalf("load latest: %v", err)
	}
	if latest.Phase != job.PhaseExploration {
		t.Errorf("phase = %q, want exploration", latest.Phase)
	}
}
