package createissue

import (
	"context"
	"testing"

	"naokiagents/core/application/usecases/issues/testutil"
	"naokiagents/core/domain/issue"
)

func TestCreateIssue(t *testing.T) {
	repo := testutil.NewMockRepo()
	uc := NewCreateIssue(repo, &testutil.MockLogger{})
	ctx := context.Background()

	iss, err := uc.Execute(ctx, Command{
		ProjectID:   "proj-1",
		Title:       "Fix bug",
		Description: "Something is broken",
		Priority:    "high",
		Labels:      []string{"bug"},
		Assignee:    "agent-1",
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if iss.ID == "" {
		t.Error("expected non-empty ID")
	}
	if iss.Title != "Fix bug" {
		t.Errorf("title = %q, want %q", iss.Title, "Fix bug")
	}
	if iss.Status != issue.StatusBacklog {
		t.Errorf("status = %q, want %q", iss.Status, issue.StatusBacklog)
	}
	if iss.Priority != issue.PriorityHigh {
		t.Errorf("priority = %d, want %d", iss.Priority, issue.PriorityHigh)
	}
	if iss.Source != "manual" {
		t.Errorf("source = %q, want %q", iss.Source, "manual")
	}
	if iss.CreatedAt.IsZero() {
		t.Error("expected created_at to be set")
	}

	got, err := repo.Get(ctx, iss.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Title != "Fix bug" {
		t.Errorf("persisted title = %q, want %q", got.Title, "Fix bug")
	}
}

func TestCreateIssueMissingTitle(t *testing.T) {
	uc := NewCreateIssue(testutil.NewMockRepo(), &testutil.MockLogger{})
	_, err := uc.Execute(context.Background(), Command{ProjectID: "proj-1"})
	if err == nil {
		t.Fatal("expected error for missing title")
	}
}

func TestCreateIssueMissingProject(t *testing.T) {
	uc := NewCreateIssue(testutil.NewMockRepo(), &testutil.MockLogger{})
	_, err := uc.Execute(context.Background(), Command{Title: "Fix"})
	if err == nil {
		t.Fatal("expected error for missing project")
	}
}

func TestCreateIssueWithDueDate(t *testing.T) {
	uc := NewCreateIssue(testutil.NewMockRepo(), &testutil.MockLogger{})
	iss, err := uc.Execute(context.Background(), Command{
		ProjectID: "proj-1",
		Title:     "Deadline task",
		DueDate:   "2026-06-01T00:00:00Z",
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if iss.DueDate == nil {
		t.Fatal("expected due_date to be set")
	}
}

func TestCreateIssueInvalidDueDate(t *testing.T) {
	uc := NewCreateIssue(testutil.NewMockRepo(), &testutil.MockLogger{})
	_, err := uc.Execute(context.Background(), Command{
		ProjectID: "proj-1",
		Title:     "Bad date",
		DueDate:   "not-a-date",
	})
	if err == nil {
		t.Fatal("expected error for invalid due_date")
	}
}

func TestCreateIssueDefaults(t *testing.T) {
	uc := NewCreateIssue(testutil.NewMockRepo(), &testutil.MockLogger{})
	iss, err := uc.Execute(context.Background(), Command{
		ProjectID: "proj-1",
		Title:     "Minimal",
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if iss.Priority != issue.PriorityMedium {
		t.Errorf("priority = %d, want %d (medium)", iss.Priority, issue.PriorityMedium)
	}
	if iss.Source != "manual" {
		t.Errorf("source = %q, want %q", iss.Source, "manual")
	}
}
