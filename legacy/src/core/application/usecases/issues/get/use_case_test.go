package getissue

import (
	"context"
	"testing"
	"time"

	"naokiagents/core/application/usecases/issues/testutil"
	"naokiagents/core/domain/issue"
)

func seed(t *testing.T, repo *testutil.MockRepo, id string) {
	t.Helper()
	now := time.Now().UTC()
	repo.Issues[id] = issue.Issue{
		ID:        id,
		ProjectID: "proj-1",
		Title:     "Test issue",
		Status:    issue.StatusBacklog,
		Priority:  issue.PriorityMedium,
		Labels:    []string{},
		Source:    "manual",
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func TestGetIssue(t *testing.T) {
	repo := testutil.NewMockRepo()
	seed(t, repo, "iss-1")
	uc := NewGetIssue(repo)

	got, err := uc.Execute(context.Background(), "iss-1")
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got.ID != "iss-1" {
		t.Errorf("id = %q, want %q", got.ID, "iss-1")
	}
	if got.Title != "Test issue" {
		t.Errorf("title = %q, want %q", got.Title, "Test issue")
	}
}

func TestGetIssueNotFound(t *testing.T) {
	uc := NewGetIssue(testutil.NewMockRepo())

	_, err := uc.Execute(context.Background(), "nope")
	if err == nil {
		t.Fatal("expected error for missing issue")
	}
}
