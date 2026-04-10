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

func setupCommentDB(t *testing.T) (*CommentRepository, *sql.DB) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		t.Fatalf("pragma: %v", err)
	}
	if err := infra.Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	// Seed account + project + issue for FK constraints.
	now := time.Now().UTC().Format(time.RFC3339Nano)
	db.Exec(`INSERT INTO accounts (id, name, email, created_at, updated_at) VALUES ('acct-1', 'test', 'test@test.com', ?, ?)`, now, now)
	db.Exec(`INSERT INTO projects (id, account_id, name, base_branch, created_at, updated_at) VALUES ('proj-1', 'acct-1', 'test-project', 'main', ?, ?)`, now, now)
	db.Exec(`INSERT INTO internal_issues (id, project_id, title, status, priority, labels, created_at, updated_at, source) VALUES ('iss-1', 'proj-1', 'Test issue', 'backlog', 'medium', '[]', ?, ?, 'manual')`, now, now)

	return NewCommentRepository(db), db
}

func newComment(id, issueID string, kind issue.CommentKind, role issue.CommentRole) issue.Comment {
	now := time.Now().UTC().Truncate(time.Millisecond)
	return issue.Comment{
		ID:        id,
		IssueID:   issueID,
		Author:    "agent-naoki",
		Role:      role,
		Kind:      kind,
		Body:      "Comment body for " + id,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func TestCommentCreateAndGet(t *testing.T) {
	repo, _ := setupCommentDB(t)
	ctx := context.Background()

	c := newComment("c-1", "iss-1", issue.KindComment, issue.RoleAgent)
	if err := repo.Create(ctx, c); err != nil {
		t.Fatalf("create: %v", err)
	}

	got, err := repo.Get(ctx, "c-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.ID != "c-1" {
		t.Errorf("id = %q, want %q", got.ID, "c-1")
	}
	if got.IssueID != "iss-1" {
		t.Errorf("issue_id = %q, want %q", got.IssueID, "iss-1")
	}
	if got.Kind != issue.KindComment {
		t.Errorf("kind = %q, want %q", got.Kind, issue.KindComment)
	}
	if got.Role != issue.RoleAgent {
		t.Errorf("role = %q, want %q", got.Role, issue.RoleAgent)
	}
	if got.ParentID != "" {
		t.Errorf("parent_id = %q, want empty", got.ParentID)
	}
}

func TestCommentGetNotFound(t *testing.T) {
	repo, _ := setupCommentDB(t)
	_, err := repo.Get(context.Background(), "nope")
	if err == nil {
		t.Fatal("expected error for missing comment")
	}
}

func TestCommentListByIssue(t *testing.T) {
	repo, _ := setupCommentDB(t)
	ctx := context.Background()

	for _, id := range []string{"c-1", "c-2", "c-3"} {
		c := newComment(id, "iss-1", issue.KindComment, issue.RoleAgent)
		if err := repo.Create(ctx, c); err != nil {
			t.Fatalf("create %s: %v", id, err)
		}
	}

	comments, err := repo.ListByIssue(ctx, "iss-1", output.ListCommentsOptions{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(comments) != 3 {
		t.Errorf("got %d comments, want 3", len(comments))
	}
}

func TestCommentListByIssueFilterKind(t *testing.T) {
	repo, _ := setupCommentDB(t)
	ctx := context.Background()

	repo.Create(ctx, newComment("c-1", "iss-1", issue.KindQuestion, issue.RoleAgent))
	repo.Create(ctx, newComment("c-2", "iss-1", issue.KindComment, issue.RoleHuman))
	repo.Create(ctx, newComment("c-3", "iss-1", issue.KindQuestion, issue.RoleAgent))

	kind := issue.KindQuestion
	comments, err := repo.ListByIssue(ctx, "iss-1", output.ListCommentsOptions{
		Filter: output.CommentFilter{Kind: &kind},
	})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(comments) != 2 {
		t.Errorf("got %d comments, want 2", len(comments))
	}
}

func TestCommentListByIssueFilterRole(t *testing.T) {
	repo, _ := setupCommentDB(t)
	ctx := context.Background()

	repo.Create(ctx, newComment("c-1", "iss-1", issue.KindComment, issue.RoleAgent))
	repo.Create(ctx, newComment("c-2", "iss-1", issue.KindComment, issue.RoleHuman))

	role := issue.RoleHuman
	comments, err := repo.ListByIssue(ctx, "iss-1", output.ListCommentsOptions{
		Filter: output.CommentFilter{Role: &role},
	})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(comments) != 1 {
		t.Errorf("got %d comments, want 1", len(comments))
	}
}

func TestCommentThreading(t *testing.T) {
	repo, _ := setupCommentDB(t)
	ctx := context.Background()

	// Create parent question
	q := newComment("q-1", "iss-1", issue.KindQuestion, issue.RoleAgent)
	if err := repo.Create(ctx, q); err != nil {
		t.Fatalf("create question: %v", err)
	}

	// Create reply answer
	a := newComment("a-1", "iss-1", issue.KindAnswer, issue.RoleHuman)
	a.ParentID = "q-1"
	if err := repo.Create(ctx, a); err != nil {
		t.Fatalf("create answer: %v", err)
	}

	// ListReplies should return the answer
	replies, err := repo.ListReplies(ctx, "q-1", output.ListCommentsOptions{})
	if err != nil {
		t.Fatalf("list replies: %v", err)
	}
	if len(replies) != 1 {
		t.Fatalf("got %d replies, want 1", len(replies))
	}
	if replies[0].ID != "a-1" {
		t.Errorf("reply id = %q, want %q", replies[0].ID, "a-1")
	}
	if replies[0].ParentID != "q-1" {
		t.Errorf("reply parent_id = %q, want %q", replies[0].ParentID, "q-1")
	}
}

func TestCommentGetUnansweredQuestions(t *testing.T) {
	repo, _ := setupCommentDB(t)
	ctx := context.Background()

	// Two questions
	repo.Create(ctx, newComment("q-1", "iss-1", issue.KindQuestion, issue.RoleAgent))
	repo.Create(ctx, newComment("q-2", "iss-1", issue.KindQuestion, issue.RoleAgent))

	// Answer only q-1
	a := newComment("a-1", "iss-1", issue.KindAnswer, issue.RoleHuman)
	a.ParentID = "q-1"
	repo.Create(ctx, a)

	unanswered, err := repo.GetUnansweredQuestions(ctx, "iss-1")
	if err != nil {
		t.Fatalf("get unanswered: %v", err)
	}
	if len(unanswered) != 1 {
		t.Fatalf("got %d unanswered, want 1", len(unanswered))
	}
	if unanswered[0].ID != "q-2" {
		t.Errorf("unanswered id = %q, want %q", unanswered[0].ID, "q-2")
	}
}

func TestCommentGetUnansweredQuestionsNone(t *testing.T) {
	repo, _ := setupCommentDB(t)
	ctx := context.Background()

	// Question with answer
	repo.Create(ctx, newComment("q-1", "iss-1", issue.KindQuestion, issue.RoleAgent))
	a := newComment("a-1", "iss-1", issue.KindAnswer, issue.RoleHuman)
	a.ParentID = "q-1"
	repo.Create(ctx, a)

	unanswered, err := repo.GetUnansweredQuestions(ctx, "iss-1")
	if err != nil {
		t.Fatalf("get unanswered: %v", err)
	}
	if len(unanswered) != 0 {
		t.Errorf("got %d unanswered, want 0", len(unanswered))
	}
}

func TestCommentCascadeDeleteIssue(t *testing.T) {
	repo, db := setupCommentDB(t)
	ctx := context.Background()

	repo.Create(ctx, newComment("c-1", "iss-1", issue.KindComment, issue.RoleAgent))

	// Delete the parent issue — comments should cascade.
	db.Exec(`DELETE FROM internal_issues WHERE id = 'iss-1'`)

	_, err := repo.Get(ctx, "c-1")
	if err == nil {
		t.Fatal("expected comment to be cascade-deleted")
	}
}

func TestCommentPagination(t *testing.T) {
	repo, _ := setupCommentDB(t)
	ctx := context.Background()

	for _, id := range []string{"c-01", "c-02", "c-03", "c-04", "c-05"} {
		repo.Create(ctx, newComment(id, "iss-1", issue.KindComment, issue.RoleAgent))
	}

	// Page 1
	page1, err := repo.ListByIssue(ctx, "iss-1", output.ListCommentsOptions{Limit: 2})
	if err != nil {
		t.Fatalf("page1: %v", err)
	}
	if len(page1) != 2 {
		t.Fatalf("page1: got %d, want 2", len(page1))
	}

	// Page 2 using cursor
	page2, err := repo.ListByIssue(ctx, "iss-1", output.ListCommentsOptions{
		Limit:  2,
		Cursor: page1[len(page1)-1].ID,
	})
	if err != nil {
		t.Fatalf("page2: %v", err)
	}
	if len(page2) != 2 {
		t.Fatalf("page2: got %d, want 2", len(page2))
	}
	if page2[0].ID == page1[0].ID {
		t.Error("page2 should not overlap with page1")
	}
}
