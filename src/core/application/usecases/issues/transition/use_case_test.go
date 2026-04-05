package transitionstatus

import (
	"context"
	"testing"
	"time"

	"naokiagents/core/application/usecases/issues/testutil"
	"naokiagents/core/domain/issue"
)

func seed(t *testing.T, repo *testutil.MockRepo, id string, status issue.Status) {
	t.Helper()
	now := time.Now().UTC()
	repo.Issues[id] = issue.Issue{
		ID:        id,
		ProjectID: "proj-1",
		Title:     "Test",
		Status:    status,
		Priority:  issue.PriorityMedium,
		Labels:    []string{},
		Source:    "manual",
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func TestTransitionBacklogToTodo(t *testing.T) {
	repo := testutil.NewMockRepo()
	seed(t, repo, "iss-1", issue.StatusBacklog)
	uc := NewTransitionStatus(repo, &testutil.MockLogger{})

	result, err := uc.Execute(context.Background(), Command{IssueID: "iss-1", NewStatus: "todo"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if result.Issue.Status != issue.StatusTodo {
		t.Errorf("status = %q, want %q", result.Issue.Status, issue.StatusTodo)
	}
	if result.Event.OldStatus != issue.StatusBacklog {
		t.Errorf("event old status = %q, want %q", result.Event.OldStatus, issue.StatusBacklog)
	}
	if result.Event.NewStatus != issue.StatusTodo {
		t.Errorf("event new status = %q, want %q", result.Event.NewStatus, issue.StatusTodo)
	}
}

func TestTransitionTodoToInProgress(t *testing.T) {
	repo := testutil.NewMockRepo()
	seed(t, repo, "iss-1", issue.StatusTodo)
	uc := NewTransitionStatus(repo, &testutil.MockLogger{})

	result, err := uc.Execute(context.Background(), Command{IssueID: "iss-1", NewStatus: "in_progress"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if result.Issue.Status != issue.StatusInProgress {
		t.Errorf("status = %q, want %q", result.Issue.Status, issue.StatusInProgress)
	}
}

func TestTransitionInProgressToDone(t *testing.T) {
	repo := testutil.NewMockRepo()
	seed(t, repo, "iss-1", issue.StatusInProgress)
	uc := NewTransitionStatus(repo, &testutil.MockLogger{})

	result, err := uc.Execute(context.Background(), Command{IssueID: "iss-1", NewStatus: "done"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if result.Issue.Status != issue.StatusDone {
		t.Errorf("status = %q, want %q", result.Issue.Status, issue.StatusDone)
	}
}

func TestTransitionToCancelled(t *testing.T) {
	for _, from := range []issue.Status{issue.StatusBacklog, issue.StatusTodo, issue.StatusInProgress} {
		t.Run(string(from), func(t *testing.T) {
			repo := testutil.NewMockRepo()
			seed(t, repo, "iss-1", from)
			uc := NewTransitionStatus(repo, &testutil.MockLogger{})

			result, err := uc.Execute(context.Background(), Command{IssueID: "iss-1", NewStatus: "cancelled"})
			if err != nil {
				t.Fatalf("execute: %v", err)
			}
			if result.Issue.Status != issue.StatusCancelled {
				t.Errorf("status = %q, want %q", result.Issue.Status, issue.StatusCancelled)
			}
		})
	}
}

func TestTransitionBackwardRejected(t *testing.T) {
	cases := []struct {
		from, to issue.Status
	}{
		{issue.StatusTodo, issue.StatusBacklog},
		{issue.StatusInProgress, issue.StatusTodo},
		{issue.StatusDone, issue.StatusInProgress},
		{issue.StatusCancelled, issue.StatusTodo},
	}
	for _, tc := range cases {
		t.Run(string(tc.from)+"_to_"+string(tc.to), func(t *testing.T) {
			repo := testutil.NewMockRepo()
			seed(t, repo, "iss-1", tc.from)
			uc := NewTransitionStatus(repo, &testutil.MockLogger{})

			_, err := uc.Execute(context.Background(), Command{IssueID: "iss-1", NewStatus: string(tc.to)})
			if err == nil {
				t.Fatalf("expected error for %s -> %s", tc.from, tc.to)
			}
		})
	}
}

func TestTransitionSameStatusNoOp(t *testing.T) {
	repo := testutil.NewMockRepo()
	seed(t, repo, "iss-1", issue.StatusTodo)
	uc := NewTransitionStatus(repo, &testutil.MockLogger{})

	result, err := uc.Execute(context.Background(), Command{IssueID: "iss-1", NewStatus: "todo"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if result.Issue.Status != issue.StatusTodo {
		t.Errorf("status = %q, want %q", result.Issue.Status, issue.StatusTodo)
	}
}

func TestTransitionNotFound(t *testing.T) {
	uc := NewTransitionStatus(testutil.NewMockRepo(), &testutil.MockLogger{})
	_, err := uc.Execute(context.Background(), Command{IssueID: "nope", NewStatus: "todo"})
	if err == nil {
		t.Fatal("expected error for missing issue")
	}
}
