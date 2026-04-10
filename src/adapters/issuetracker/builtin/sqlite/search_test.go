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

func setupSearchTest(t *testing.T) (*Repository, *sql.DB) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	db.SetMaxOpenConns(1)
	db.Exec("PRAGMA foreign_keys=ON")
	if err := infra.Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	now := "2026-01-01T00:00:00Z"
	db.Exec(`INSERT INTO accounts (id, name, email, created_at, updated_at) VALUES ('acct-1', 'test', 'test@test.com', ?, ?)`, now, now)
	db.Exec(`INSERT INTO projects (id, account_id, name, base_branch, created_at, updated_at) VALUES ('proj-1', 'acct-1', 'test-project', 'main', ?, ?)`, now, now)

	repo := New(db)
	t.Cleanup(func() { db.Close() })
	return repo, db
}

func TestSearchByTitle(t *testing.T) {
	repo, _ := setupSearchTest(t)
	ctx := context.Background()
	now := time.Now().UTC()

	repo.Create(ctx, issue.Issue{ID: "1", ProjectID: "proj-1", Title: "Fix authentication bug", Status: issue.StatusTodo, CreatedAt: now, UpdatedAt: now})
	repo.Create(ctx, issue.Issue{ID: "2", ProjectID: "proj-1", Title: "Add search feature", Status: issue.StatusTodo, CreatedAt: now, UpdatedAt: now})
	repo.Create(ctx, issue.Issue{ID: "3", ProjectID: "proj-1", Title: "Update docs", Status: issue.StatusTodo, CreatedAt: now, UpdatedAt: now})

	search := "auth"
	issues, err := repo.ListByProject(ctx, "proj-1", output.ListIssuesOptions{
		Filter: output.IssueFilter{Search: &search},
	})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(issues) != 1 {
		t.Fatalf("expected 1 result, got %d", len(issues))
	}
	if issues[0].ID != "1" {
		t.Errorf("expected issue 1, got %s", issues[0].ID)
	}
}

func TestSearchByDescription(t *testing.T) {
	repo, _ := setupSearchTest(t)
	ctx := context.Background()
	now := time.Now().UTC()

	repo.Create(ctx, issue.Issue{ID: "1", ProjectID: "proj-1", Title: "Bug", Description: "The login page crashes", Status: issue.StatusTodo, CreatedAt: now, UpdatedAt: now})
	repo.Create(ctx, issue.Issue{ID: "2", ProjectID: "proj-1", Title: "Feature", Description: "Add a dashboard", Status: issue.StatusTodo, CreatedAt: now, UpdatedAt: now})

	search := "login"
	issues, err := repo.ListByProject(ctx, "proj-1", output.ListIssuesOptions{
		Filter: output.IssueFilter{Search: &search},
	})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(issues) != 1 {
		t.Fatalf("expected 1 result, got %d", len(issues))
	}
	if issues[0].ID != "1" {
		t.Errorf("expected issue 1, got %s", issues[0].ID)
	}
}

func TestSearchWithSpecialChars(t *testing.T) {
	repo, _ := setupSearchTest(t)
	ctx := context.Background()
	now := time.Now().UTC()

	repo.Create(ctx, issue.Issue{ID: "1", ProjectID: "proj-1", Title: "Fix 100% CPU usage", Status: issue.StatusTodo, CreatedAt: now, UpdatedAt: now})
	repo.Create(ctx, issue.Issue{ID: "2", ProjectID: "proj-1", Title: "Other issue", Status: issue.StatusTodo, CreatedAt: now, UpdatedAt: now})

	// The % should be escaped and not act as a wildcard.
	search := "100%"
	issues, err := repo.ListByProject(ctx, "proj-1", output.ListIssuesOptions{
		Filter: output.IssueFilter{Search: &search},
	})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(issues) != 1 {
		t.Fatalf("expected 1 result, got %d", len(issues))
	}
}

func TestSearchEmptyResults(t *testing.T) {
	repo, _ := setupSearchTest(t)
	ctx := context.Background()
	now := time.Now().UTC()

	repo.Create(ctx, issue.Issue{ID: "1", ProjectID: "proj-1", Title: "Some issue", Status: issue.StatusTodo, CreatedAt: now, UpdatedAt: now})

	search := "nonexistent"
	issues, err := repo.ListByProject(ctx, "proj-1", output.ListIssuesOptions{
		Filter: output.IssueFilter{Search: &search},
	})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(issues) != 0 {
		t.Errorf("expected 0 results, got %d", len(issues))
	}
}
