package listissues

import (
	"context"
	"testing"
	"time"

	"naokiagents/core/application/usecases/issues/testutil"
	"naokiagents/core/domain/issue"
)

func seedIssues(t *testing.T, repo *testutil.MockRepo) {
	t.Helper()
	now := time.Now().UTC()
	for _, iss := range []issue.Issue{
		{ID: "iss-1", ProjectID: "proj-1", Title: "First", Status: issue.StatusBacklog, Priority: issue.PriorityLow, Labels: []string{}, Source: "manual", CreatedAt: now, UpdatedAt: now},
		{ID: "iss-2", ProjectID: "proj-1", Title: "Second", Status: issue.StatusTodo, Priority: issue.PriorityHigh, Labels: []string{"bug"}, Source: "manual", CreatedAt: now, UpdatedAt: now},
		{ID: "iss-3", ProjectID: "proj-1", Title: "Third", Status: issue.StatusTodo, Priority: issue.PriorityMedium, Labels: []string{}, Source: "manual", CreatedAt: now, UpdatedAt: now},
		{ID: "iss-4", ProjectID: "proj-2", Title: "Other project", Status: issue.StatusBacklog, Priority: issue.PriorityMedium, Labels: []string{}, Source: "manual", CreatedAt: now, UpdatedAt: now},
	} {
		repo.Issues[iss.ID] = iss
	}
}

func TestListIssuesNoFilter(t *testing.T) {
	repo := testutil.NewMockRepo()
	seedIssues(t, repo)
	uc := NewListIssues(repo)

	resp, err := uc.Execute(context.Background(), Command{ProjectID: "proj-1"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(resp.Issues) != 3 {
		t.Errorf("got %d issues, want 3", len(resp.Issues))
	}
}

func TestListIssuesFilterStatus(t *testing.T) {
	repo := testutil.NewMockRepo()
	seedIssues(t, repo)
	uc := NewListIssues(repo)

	resp, err := uc.Execute(context.Background(), Command{ProjectID: "proj-1", Status: "todo"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(resp.Issues) != 2 {
		t.Errorf("got %d issues, want 2", len(resp.Issues))
	}
	for _, iss := range resp.Issues {
		if iss.Status != issue.StatusTodo {
			t.Errorf("issue %s has status %q, want %q", iss.ID, iss.Status, issue.StatusTodo)
		}
	}
}

func TestListIssuesFilterPriority(t *testing.T) {
	repo := testutil.NewMockRepo()
	seedIssues(t, repo)
	uc := NewListIssues(repo)

	resp, err := uc.Execute(context.Background(), Command{ProjectID: "proj-1", Priority: "high"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(resp.Issues) != 1 {
		t.Errorf("got %d issues, want 1", len(resp.Issues))
	}
}

func TestListIssuesMissingProject(t *testing.T) {
	uc := NewListIssues(testutil.NewMockRepo())

	_, err := uc.Execute(context.Background(), Command{})
	if err == nil {
		t.Fatal("expected error for missing project_id")
	}
}

func TestListIssuesEmptyResult(t *testing.T) {
	uc := NewListIssues(testutil.NewMockRepo())

	resp, err := uc.Execute(context.Background(), Command{ProjectID: "proj-empty"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(resp.Issues) != 0 {
		t.Errorf("got %d issues, want 0", len(resp.Issues))
	}
	if resp.NextCursor != "" {
		t.Errorf("expected empty cursor, got %q", resp.NextCursor)
	}
}

func TestListIssuesPagination(t *testing.T) {
	repo := testutil.NewMockRepo()
	seedIssues(t, repo)
	uc := NewListIssues(repo)

	resp, err := uc.Execute(context.Background(), Command{ProjectID: "proj-1", Limit: 2})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(resp.Issues) != 2 {
		t.Errorf("got %d issues, want 2", len(resp.Issues))
	}
	if resp.NextCursor == "" {
		t.Error("expected non-empty next cursor when more results exist")
	}
}

func TestListIssuesInvalidDueFrom(t *testing.T) {
	uc := NewListIssues(testutil.NewMockRepo())

	_, err := uc.Execute(context.Background(), Command{ProjectID: "proj-1", DueFrom: "bad-date"})
	if err == nil {
		t.Fatal("expected error for invalid due_from")
	}
}

func TestListIssuesInvalidDueTo(t *testing.T) {
	uc := NewListIssues(testutil.NewMockRepo())

	_, err := uc.Execute(context.Background(), Command{ProjectID: "proj-1", DueTo: "bad-date"})
	if err == nil {
		t.Fatal("expected error for invalid due_to")
	}
}
