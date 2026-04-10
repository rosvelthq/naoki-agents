package sqlite

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/ports/output"
	infra "naokiagents/infrastructure/sqlite"

	_ "modernc.org/sqlite"
)

func seedProject(t *testing.T, db *sql.DB) {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	db.Exec(`INSERT INTO accounts (id, name, email, created_at, updated_at) VALUES ('acct-1', 'test', 'test@test.com', ?, ?)`, now, now)
	db.Exec(`INSERT INTO projects (id, account_id, name, base_branch, created_at, updated_at) VALUES ('proj-1', 'acct-1', 'test-project', 'main', ?, ?)`, now, now)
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

func newIssue(id string) issue.Issue {
	now := time.Now().UTC().Truncate(time.Millisecond)
	return issue.Issue{
		ID:          id,
		ProjectID:   "proj-1",
		Title:       "Test issue " + id,
		Description: "A test issue",
		Status:      issue.StatusBacklog,
		Priority:    issue.PriorityMedium,
		Labels:      []string{"bug"},
		Assignee:    "agent-1",
		Source:      "manual",
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

func TestCreateAndGet(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedProject(t, repo.db)

	iss := newIssue("iss-1")
	if err := repo.Create(ctx, iss); err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := repo.Get(ctx, "iss-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Title != iss.Title {
		t.Errorf("title = %q, want %q", got.Title, iss.Title)
	}
	if got.Status != issue.StatusBacklog {
		t.Errorf("status = %q, want %q", got.Status, issue.StatusBacklog)
	}
	if got.Priority != issue.PriorityMedium {
		t.Errorf("priority = %d, want %d", got.Priority, issue.PriorityMedium)
	}
	if got.ProjectID != "proj-1" {
		t.Errorf("project_id = %q, want %q", got.ProjectID, "proj-1")
	}
	if len(got.Labels) != 1 || got.Labels[0] != "bug" {
		t.Errorf("labels = %v, want [bug]", got.Labels)
	}
}

func TestGetNotFound(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedProject(t, repo.db)

	_, err := repo.Get(ctx, "nonexistent")
	if err == nil {
		t.Fatal("expected error for missing issue")
	}
}

func TestUpdate(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedProject(t, repo.db)

	iss := newIssue("iss-1")
	if err := repo.Create(ctx, iss); err != nil {
		t.Fatalf("create: %v", err)
	}

	iss.Title = "Updated title"
	iss.Status = issue.StatusTodo
	iss.Priority = issue.PriorityHigh
	due := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Millisecond)
	iss.DueDate = &due
	iss.UpdatedAt = time.Now().UTC().Truncate(time.Millisecond)

	if err := repo.Update(ctx, iss); err != nil {
		t.Fatalf("update: %v", err)
	}

	got, err := repo.Get(ctx, "iss-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Title != "Updated title" {
		t.Errorf("title = %q, want %q", got.Title, "Updated title")
	}
	if got.Status != issue.StatusTodo {
		t.Errorf("status = %q, want %q", got.Status, issue.StatusTodo)
	}
	if got.DueDate == nil {
		t.Fatal("expected due_date to be set")
	}
}

func TestUpdateNotFound(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedProject(t, repo.db)

	iss := newIssue("nonexistent")
	if err := repo.Update(ctx, iss); err == nil {
		t.Fatal("expected error for missing issue")
	}
}

func TestDelete(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedProject(t, repo.db)

	iss := newIssue("iss-1")
	if err := repo.Create(ctx, iss); err != nil {
		t.Fatalf("create: %v", err)
	}

	if err := repo.Delete(ctx, "iss-1"); err != nil {
		t.Fatalf("delete: %v", err)
	}

	_, err := repo.Get(ctx, "iss-1")
	if err == nil {
		t.Fatal("expected error after deletion")
	}
}

func TestDeleteNotFound(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedProject(t, repo.db)

	if err := repo.Delete(ctx, "nonexistent"); err == nil {
		t.Fatal("expected error for missing issue")
	}
}

func TestListByProjectNoFilter(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedProject(t, repo.db)

	for _, id := range []string{"iss-1", "iss-2", "iss-3"} {
		if err := repo.Create(ctx, newIssue(id)); err != nil {
			t.Fatalf("create %s: %v", id, err)
		}
	}

	issues, err := repo.ListByProject(ctx, "proj-1", output.ListIssuesOptions{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(issues) != 3 {
		t.Errorf("got %d issues, want 3", len(issues))
	}
}

func TestListByProjectFilterStatus(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedProject(t, repo.db)

	iss1 := newIssue("iss-1")
	iss2 := newIssue("iss-2")
	iss2.Status = issue.StatusTodo
	for _, iss := range []issue.Issue{iss1, iss2} {
		if err := repo.Create(ctx, iss); err != nil {
			t.Fatalf("create: %v", err)
		}
	}

	status := issue.StatusTodo
	issues, err := repo.ListByProject(ctx, "proj-1", output.ListIssuesOptions{Filter: output.IssueFilter{Status: &status}})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(issues) != 1 {
		t.Fatalf("got %d issues, want 1", len(issues))
	}
	if issues[0].ID != "iss-2" {
		t.Errorf("id = %q, want iss-2", issues[0].ID)
	}
}

func TestListByProjectFilterPriority(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedProject(t, repo.db)

	iss1 := newIssue("iss-1")
	iss2 := newIssue("iss-2")
	iss2.Priority = issue.PriorityUrgent
	for _, iss := range []issue.Issue{iss1, iss2} {
		if err := repo.Create(ctx, iss); err != nil {
			t.Fatalf("create: %v", err)
		}
	}

	p := issue.PriorityUrgent
	issues, err := repo.ListByProject(ctx, "proj-1", output.ListIssuesOptions{Filter: output.IssueFilter{Priority: &p}})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(issues) != 1 {
		t.Fatalf("got %d issues, want 1", len(issues))
	}
	if issues[0].ID != "iss-2" {
		t.Errorf("id = %q, want iss-2", issues[0].ID)
	}
}

func TestListByProjectFilterAssignee(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedProject(t, repo.db)

	iss1 := newIssue("iss-1")
	iss2 := newIssue("iss-2")
	iss2.Assignee = "agent-2"
	for _, iss := range []issue.Issue{iss1, iss2} {
		if err := repo.Create(ctx, iss); err != nil {
			t.Fatalf("create: %v", err)
		}
	}

	a := "agent-2"
	issues, err := repo.ListByProject(ctx, "proj-1", output.ListIssuesOptions{Filter: output.IssueFilter{Assignee: &a}})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(issues) != 1 {
		t.Fatalf("got %d issues, want 1", len(issues))
	}
	if issues[0].ID != "iss-2" {
		t.Errorf("id = %q, want iss-2", issues[0].ID)
	}
}

func TestGetByExternalID(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedProject(t, repo.db)

	iss := newIssue("iss-1")
	iss.ExternalID = "ext-123"
	iss.Source = "github"
	if err := repo.Create(ctx, iss); err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := repo.GetByExternalID(ctx, "proj-1", "github", "ext-123")
	if err != nil {
		t.Fatalf("get by external: %v", err)
	}
	if got.ID != "iss-1" {
		t.Errorf("id = %q, want iss-1", got.ID)
	}
}

func TestGetByExternalIDNotFound(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedProject(t, repo.db)

	_, err := repo.GetByExternalID(ctx, "proj-1", "github", "nope")
	if err == nil {
		t.Fatal("expected error for missing external id")
	}
}

func TestCountByStatus(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedProject(t, repo.db)

	issues := []issue.Issue{
		newIssue("iss-1"),
		newIssue("iss-2"),
		newIssue("iss-3"),
	}
	issues[1].Status = issue.StatusTodo
	issues[2].Status = issue.StatusTodo
	for _, iss := range issues {
		if err := repo.Create(ctx, iss); err != nil {
			t.Fatalf("create: %v", err)
		}
	}

	counts, err := repo.CountByStatus(ctx, "proj-1")
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if counts[issue.StatusBacklog] != 1 {
		t.Errorf("backlog = %d, want 1", counts[issue.StatusBacklog])
	}
	if counts[issue.StatusTodo] != 2 {
		t.Errorf("todo = %d, want 2", counts[issue.StatusTodo])
	}
}

func TestOptionalFields(t *testing.T) {
	repo := setupTestDB(t)
	ctx := context.Background()
	seedProject(t, repo.db)

	iss := newIssue("iss-1")
	due := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	iss.DueDate = &due
	iss.ExternalID = "ext-1"
	iss.SourceURL = "https://example.com/ext-1"
	now := time.Now().UTC().Truncate(time.Millisecond)
	iss.SyncedAt = &now

	if err := repo.Create(ctx, iss); err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := repo.Get(ctx, "iss-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.DueDate == nil {
		t.Fatal("expected due_date")
	}
	if got.ExternalID != "ext-1" {
		t.Errorf("external_id = %q, want ext-1", got.ExternalID)
	}
	if got.SourceURL != "https://example.com/ext-1" {
		t.Errorf("source_url = %q, want https://example.com/ext-1", got.SourceURL)
	}
	if got.SyncedAt == nil {
		t.Fatal("expected synced_at")
	}
}
