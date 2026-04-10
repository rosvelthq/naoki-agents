package updateissue

import (
	"context"
	"testing"
	"time"

	"naokiagents/core/application/usecases/issues/testutil"
	"naokiagents/core/domain/issue"
)

func seed(t *testing.T, repo *testutil.MockRepo) {
	t.Helper()
	now := time.Now().UTC()
	repo.Issues["iss-1"] = issue.Issue{
		ID:          "iss-1",
		ProjectID:   "proj-1",
		Title:       "Original title",
		Description: "Original desc",
		Status:      issue.StatusBacklog,
		Priority:    issue.PriorityMedium,
		Labels:      []string{"bug"},
		Assignee:    "agent-1",
		Source:      "manual",
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

func TestUpdateIssuePartial(t *testing.T) {
	repo := testutil.NewMockRepo()
	seed(t, repo)
	uc := NewUpdateIssue(repo, &testutil.MockLogger{})
	ctx := context.Background()

	newTitle := "Updated title"
	newPriority := "urgent"
	iss, err := uc.Execute(ctx, Command{
		IssueID:  "iss-1",
		Title:    &newTitle,
		Priority: &newPriority,
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if iss.Title != "Updated title" {
		t.Errorf("title = %q, want %q", iss.Title, "Updated title")
	}
	if iss.Priority != issue.PriorityUrgent {
		t.Errorf("priority = %d, want %d", iss.Priority, issue.PriorityUrgent)
	}
	// Unchanged fields
	if iss.Description != "Original desc" {
		t.Errorf("description changed unexpectedly: %q", iss.Description)
	}
	if iss.Assignee != "agent-1" {
		t.Errorf("assignee changed unexpectedly: %q", iss.Assignee)
	}
}

func TestUpdateIssueEmptyTitle(t *testing.T) {
	repo := testutil.NewMockRepo()
	seed(t, repo)
	uc := NewUpdateIssue(repo, &testutil.MockLogger{})

	empty := ""
	_, err := uc.Execute(context.Background(), Command{IssueID: "iss-1", Title: &empty})
	if err == nil {
		t.Fatal("expected error for empty title")
	}
}

func TestUpdateIssueNotFound(t *testing.T) {
	uc := NewUpdateIssue(testutil.NewMockRepo(), &testutil.MockLogger{})
	newTitle := "x"
	_, err := uc.Execute(context.Background(), Command{IssueID: "nope", Title: &newTitle})
	if err == nil {
		t.Fatal("expected error for missing issue")
	}
}

func TestUpdateIssueClearDueDate(t *testing.T) {
	repo := testutil.NewMockRepo()
	seed(t, repo)
	due := time.Now().Add(24 * time.Hour)
	iss := repo.Issues["iss-1"]
	iss.DueDate = &due
	repo.Issues["iss-1"] = iss

	uc := NewUpdateIssue(repo, &testutil.MockLogger{})
	empty := ""
	got, err := uc.Execute(context.Background(), Command{IssueID: "iss-1", DueDate: &empty})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got.DueDate != nil {
		t.Error("expected due_date to be cleared")
	}
}

func TestUpdateIssueBumpsUpdatedAt(t *testing.T) {
	repo := testutil.NewMockRepo()
	now := time.Now().UTC()
	// Set created_at to 1 second ago to ensure updated_at is strictly after.
	past := now.Add(-time.Second)
	iss := repo.Issues["iss-1"]
	if iss.ID == "" {
		seed(t, repo)
	}
	iss = repo.Issues["iss-1"]
	iss.UpdatedAt = past
	repo.Issues["iss-1"] = iss

	uc := NewUpdateIssue(repo, &testutil.MockLogger{})
	newDesc := "new"
	got, err := uc.Execute(context.Background(), Command{IssueID: "iss-1", Description: &newDesc})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if !got.UpdatedAt.After(past) {
		t.Error("expected updated_at to be bumped")
	}
}
