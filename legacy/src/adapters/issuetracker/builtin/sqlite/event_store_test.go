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

func setupEventStoreTest(t *testing.T) (*EventStore, *Repository) {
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
	es := NewEventStore(db)
	t.Cleanup(func() { db.Close() })
	return es, repo
}

func TestEventStoreStoreAndList(t *testing.T) {
	es, repo := setupEventStoreTest(t)
	ctx := context.Background()
	now := time.Now().UTC()

	// Create an issue first (FK constraint).
	repo.Create(ctx, issue.Issue{ID: "iss-1", ProjectID: "proj-1", Title: "Test", Status: issue.StatusBacklog, CreatedAt: now, UpdatedAt: now})

	// Store events.
	err := es.Store(ctx, output.IssueEvent{
		ID: "evt-1", IssueID: "iss-1", ProjectID: "proj-1",
		EventType: "created", Payload: `{"title":"Test"}`, CreatedAt: now,
	})
	if err != nil {
		t.Fatalf("store: %v", err)
	}

	err = es.Store(ctx, output.IssueEvent{
		ID: "evt-2", IssueID: "iss-1", ProjectID: "proj-1",
		EventType: "status_changed", Payload: `{"old":"backlog","new":"todo"}`,
		CreatedAt: now.Add(time.Minute),
	})
	if err != nil {
		t.Fatalf("store: %v", err)
	}

	// List all.
	events, err := es.ListByProject(ctx, "proj-1", output.EventQueryOptions{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(events))
	}
	// Should be newest first.
	if events[0].ID != "evt-2" {
		t.Errorf("expected evt-2 first, got %s", events[0].ID)
	}
}

func TestEventStoreFilterByType(t *testing.T) {
	es, repo := setupEventStoreTest(t)
	ctx := context.Background()
	now := time.Now().UTC()

	repo.Create(ctx, issue.Issue{ID: "iss-1", ProjectID: "proj-1", Title: "Test", Status: issue.StatusBacklog, CreatedAt: now, UpdatedAt: now})

	es.Store(ctx, output.IssueEvent{ID: "evt-1", IssueID: "iss-1", ProjectID: "proj-1", EventType: "created", Payload: "{}", CreatedAt: now})
	es.Store(ctx, output.IssueEvent{ID: "evt-2", IssueID: "iss-1", ProjectID: "proj-1", EventType: "status_changed", Payload: "{}", CreatedAt: now})

	evtType := "created"
	events, err := es.ListByProject(ctx, "proj-1", output.EventQueryOptions{EventType: &evtType})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
}

func TestEventStoreFilterBySince(t *testing.T) {
	es, repo := setupEventStoreTest(t)
	ctx := context.Background()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	repo.Create(ctx, issue.Issue{ID: "iss-1", ProjectID: "proj-1", Title: "Test", Status: issue.StatusBacklog, CreatedAt: base, UpdatedAt: base})

	es.Store(ctx, output.IssueEvent{ID: "evt-1", IssueID: "iss-1", ProjectID: "proj-1", EventType: "created", Payload: "{}", CreatedAt: base})
	es.Store(ctx, output.IssueEvent{ID: "evt-2", IssueID: "iss-1", ProjectID: "proj-1", EventType: "status_changed", Payload: "{}", CreatedAt: base.Add(2 * time.Hour)})

	since := base.Add(time.Hour)
	events, err := es.ListByProject(ctx, "proj-1", output.EventQueryOptions{Since: &since})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].ID != "evt-2" {
		t.Errorf("expected evt-2, got %s", events[0].ID)
	}
}

func TestEventStoreEmptyProject(t *testing.T) {
	es, _ := setupEventStoreTest(t)
	ctx := context.Background()

	events, err := es.ListByProject(ctx, "nonexistent", output.EventQueryOptions{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(events) != 0 {
		t.Errorf("expected 0 events, got %d", len(events))
	}
}
