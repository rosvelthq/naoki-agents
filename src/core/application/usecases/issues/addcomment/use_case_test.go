package addcomment

import (
	"context"
	"testing"
	"time"

	"naokiagents/core/application/usecases/issues/testutil"
	"naokiagents/core/domain/issue"
)

func seedIssue(t *testing.T, repo *testutil.MockRepo) {
	t.Helper()
	now := time.Now().UTC()
	repo.Issues["iss-1"] = issue.Issue{
		ID:        "iss-1",
		ProjectID: "proj-1",
		Title:     "Test issue",
		Status:    issue.StatusTodo,
		Priority:  issue.PriorityMedium,
		Labels:    []string{},
		Source:    "manual",
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func TestAddComment(t *testing.T) {
	issueRepo := testutil.NewMockRepo()
	commentRepo := testutil.NewMockCommentRepo()
	seedIssue(t, issueRepo)

	uc := NewAddComment(commentRepo, issueRepo, &testutil.MockLogger{})
	c, err := uc.Execute(context.Background(), Command{
		IssueID: "iss-1",
		Author:  "naoki",
		Role:    "agent",
		Kind:    "question",
		Body:    "What is the expected behavior?",
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if c.ID == "" {
		t.Error("expected non-empty ID")
	}
	if c.Kind != issue.KindQuestion {
		t.Errorf("kind = %q, want %q", c.Kind, issue.KindQuestion)
	}
	if c.Role != issue.RoleAgent {
		t.Errorf("role = %q, want %q", c.Role, issue.RoleAgent)
	}

	// Verify persisted.
	got, err := commentRepo.Get(context.Background(), c.ID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Body != "What is the expected behavior?" {
		t.Errorf("body = %q", got.Body)
	}
}

func TestAddCommentEmptyBody(t *testing.T) {
	uc := NewAddComment(testutil.NewMockCommentRepo(), testutil.NewMockRepo(), &testutil.MockLogger{})
	_, err := uc.Execute(context.Background(), Command{
		IssueID: "iss-1",
		Author:  "naoki",
		Role:    "agent",
		Kind:    "comment",
	})
	if err == nil {
		t.Fatal("expected error for empty body")
	}
}

func TestAddCommentInvalidRole(t *testing.T) {
	issueRepo := testutil.NewMockRepo()
	seedIssue(t, issueRepo)
	uc := NewAddComment(testutil.NewMockCommentRepo(), issueRepo, &testutil.MockLogger{})

	_, err := uc.Execute(context.Background(), Command{
		IssueID: "iss-1",
		Author:  "naoki",
		Role:    "alien",
		Kind:    "comment",
		Body:    "Hello",
	})
	if err == nil {
		t.Fatal("expected error for invalid role")
	}
}

func TestAddCommentInvalidKind(t *testing.T) {
	issueRepo := testutil.NewMockRepo()
	seedIssue(t, issueRepo)
	uc := NewAddComment(testutil.NewMockCommentRepo(), issueRepo, &testutil.MockLogger{})

	_, err := uc.Execute(context.Background(), Command{
		IssueID: "iss-1",
		Author:  "naoki",
		Role:    "agent",
		Kind:    "rant",
		Body:    "Hello",
	})
	if err == nil {
		t.Fatal("expected error for invalid kind")
	}
}

func TestAddCommentIssueNotFound(t *testing.T) {
	uc := NewAddComment(testutil.NewMockCommentRepo(), testutil.NewMockRepo(), &testutil.MockLogger{})
	_, err := uc.Execute(context.Background(), Command{
		IssueID: "nope",
		Author:  "naoki",
		Role:    "agent",
		Kind:    "comment",
		Body:    "Hello",
	})
	if err == nil {
		t.Fatal("expected error for missing issue")
	}
}

func TestAddCommentParentNotFound(t *testing.T) {
	issueRepo := testutil.NewMockRepo()
	seedIssue(t, issueRepo)
	uc := NewAddComment(testutil.NewMockCommentRepo(), issueRepo, &testutil.MockLogger{})

	_, err := uc.Execute(context.Background(), Command{
		IssueID:  "iss-1",
		ParentID: "ghost",
		Author:   "human",
		Role:     "human",
		Kind:     "answer",
		Body:     "Reply to nothing",
	})
	if err == nil {
		t.Fatal("expected error for missing parent")
	}
}

func TestAddCommentWithParent(t *testing.T) {
	issueRepo := testutil.NewMockRepo()
	commentRepo := testutil.NewMockCommentRepo()
	seedIssue(t, issueRepo)

	uc := NewAddComment(commentRepo, issueRepo, &testutil.MockLogger{})

	// Create parent question.
	q, err := uc.Execute(context.Background(), Command{
		IssueID: "iss-1",
		Author:  "naoki",
		Role:    "agent",
		Kind:    "question",
		Body:    "Clarification needed",
	})
	if err != nil {
		t.Fatalf("create question: %v", err)
	}

	// Create answer reply.
	a, err := uc.Execute(context.Background(), Command{
		IssueID:  "iss-1",
		ParentID: q.ID,
		Author:   "human",
		Role:     "human",
		Kind:     "answer",
		Body:     "Here is the answer",
	})
	if err != nil {
		t.Fatalf("create answer: %v", err)
	}
	if a.ParentID != q.ID {
		t.Errorf("parent_id = %q, want %q", a.ParentID, q.ID)
	}
}
