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

func TestEnqueueAndGetByID(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()

	j := job.New("job-1", "issue-1", 5)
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
}

func TestDequeuePriorityOrdering(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()

	// Enqueue low priority first, high priority second.
	low := job.New("job-low", "issue-1", 1)
	high := job.New("job-high", "issue-2", 10)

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

	repo.Enqueue(ctx, job.New("job-1", "issue-1", 5))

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

	j := job.New("job-1", "issue-1", 5)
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

	j := job.New("job-1", "issue-1", 5)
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

	repo.Enqueue(ctx, job.New("job-1", "issue-1", 5))
	repo.Enqueue(ctx, job.New("job-2", "issue-2", 3))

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

	repo.Enqueue(ctx, job.New("job-1", "issue-1", 5))
	err := repo.Enqueue(ctx, job.New("job-2", "issue-1", 3))
	if err == nil {
		t.Error("expected error for duplicate active issue")
	}
}

func TestHeartbeat(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()

	repo.Enqueue(ctx, job.New("job-1", "issue-1", 5))
	repo.Dequeue(ctx)

	if err := repo.Heartbeat(ctx, "job-1", "worker-1"); err != nil {
		t.Fatalf("heartbeat: %v", err)
	}

	// Heartbeat on non-running job should fail.
	if err := repo.Heartbeat(ctx, "nonexistent", "worker-1"); err == nil {
		t.Error("expected error for non-running job heartbeat")
	}
}

func TestReclaimStale(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()

	repo.Enqueue(ctx, job.New("job-1", "issue-1", 5))
	repo.Dequeue(ctx)

	// Set locked_at to the past using the same format as datetime('now').
	past := time.Now().UTC().Add(-1 * time.Hour).Format("2006-01-02 15:04:05")
	repo.db.ExecContext(ctx, "UPDATE jobs SET locked_by = 'w1', locked_at = ? WHERE id = 'job-1'", past)

	n, err := repo.ReclaimStale(ctx, 30*time.Minute)
	if err != nil {
		t.Fatalf("reclaim: %v", err)
	}
	if n != 1 {
		t.Errorf("reclaimed %d, want 1", n)
	}

	got, _ := repo.GetByID(ctx, "job-1")
	if got.Status != job.StatusPending {
		t.Errorf("status = %q, want pending", got.Status)
	}
}

func TestCheckpointUpsert(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()

	repo.Enqueue(ctx, job.New("job-1", "issue-1", 5))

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

	repo.Enqueue(ctx, job.New("job-1", "issue-1", 5))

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
