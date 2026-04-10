package listcomments

import (
	"context"
	"testing"
	"time"

	"naokiagents/core/application/usecases/issues/testutil"
	"naokiagents/core/domain/issue"
)

func seedComments(t *testing.T, repo *testutil.MockCommentRepo) {
	t.Helper()
	now := time.Now().UTC()
	for _, c := range []issue.Comment{
		{ID: "c-1", IssueID: "iss-1", Author: "naoki", Role: issue.RoleAgent, Kind: issue.KindQuestion, Body: "Q1", CreatedAt: now, UpdatedAt: now},
		{ID: "c-2", IssueID: "iss-1", Author: "human", Role: issue.RoleHuman, Kind: issue.KindAnswer, Body: "A1", ParentID: "c-1", CreatedAt: now, UpdatedAt: now},
		{ID: "c-3", IssueID: "iss-1", Author: "naoki", Role: issue.RoleAgent, Kind: issue.KindDecision, Body: "D1", CreatedAt: now, UpdatedAt: now},
		{ID: "c-4", IssueID: "iss-2", Author: "naoki", Role: issue.RoleAgent, Kind: issue.KindComment, Body: "Other", CreatedAt: now, UpdatedAt: now},
	} {
		repo.Comments[c.ID] = c
	}
}

func TestListCommentsNoFilter(t *testing.T) {
	repo := testutil.NewMockCommentRepo()
	seedComments(t, repo)
	uc := NewListComments(repo)

	resp, err := uc.Execute(context.Background(), Command{IssueID: "iss-1"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(resp.Comments) != 3 {
		t.Errorf("got %d comments, want 3", len(resp.Comments))
	}
}

func TestListCommentsFilterKind(t *testing.T) {
	repo := testutil.NewMockCommentRepo()
	seedComments(t, repo)
	uc := NewListComments(repo)

	resp, err := uc.Execute(context.Background(), Command{IssueID: "iss-1", Kind: "question"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(resp.Comments) != 1 {
		t.Errorf("got %d comments, want 1", len(resp.Comments))
	}
}

func TestListCommentsEmpty(t *testing.T) {
	uc := NewListComments(testutil.NewMockCommentRepo())

	resp, err := uc.Execute(context.Background(), Command{IssueID: "empty"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(resp.Comments) != 0 {
		t.Errorf("got %d comments, want 0", len(resp.Comments))
	}
	if resp.NextCursor != "" {
		t.Errorf("expected empty cursor, got %q", resp.NextCursor)
	}
}

func TestListCommentsMissingIssueID(t *testing.T) {
	uc := NewListComments(testutil.NewMockCommentRepo())

	_, err := uc.Execute(context.Background(), Command{})
	if err == nil {
		t.Fatal("expected error for missing issue_id")
	}
}

func TestListCommentsInvalidKind(t *testing.T) {
	uc := NewListComments(testutil.NewMockCommentRepo())

	_, err := uc.Execute(context.Background(), Command{IssueID: "iss-1", Kind: "nonsense"})
	if err == nil {
		t.Fatal("expected error for invalid kind")
	}
}

func TestListCommentsReplies(t *testing.T) {
	repo := testutil.NewMockCommentRepo()
	seedComments(t, repo)
	uc := NewListComments(repo)

	resp, err := uc.ExecuteReplies(context.Background(), "c-1", Command{})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(resp.Comments) != 1 {
		t.Errorf("got %d replies, want 1", len(resp.Comments))
	}
}
