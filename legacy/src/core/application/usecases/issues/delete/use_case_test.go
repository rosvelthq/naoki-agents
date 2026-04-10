package deleteissue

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

func TestDeleteIssue(t *testing.T) {
	repo := testutil.NewMockRepo()
	seed(t, repo, "iss-1")
	uc := NewDeleteIssue(repo, &testutil.MockLogger{})

	if err := uc.Execute(context.Background(), "iss-1"); err != nil {
		t.Fatalf("execute: %v", err)
	}

	_, err := repo.Get(context.Background(), "iss-1")
	if err == nil {
		t.Fatal("expected issue to be deleted")
	}
}

func TestDeleteIssueNotFound(t *testing.T) {
	uc := NewDeleteIssue(testutil.NewMockRepo(), &testutil.MockLogger{})

	err := uc.Execute(context.Background(), "nope")
	if err == nil {
		t.Fatal("expected error for missing issue")
	}
}
