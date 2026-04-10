package comments

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	sqlitebuiltinissue "naokiagents/adapters/issuetracker/builtin/sqlite"
	infra "naokiagents/infrastructure/sqlite"

	_ "modernc.org/sqlite"
)

func setupTestHandler(t *testing.T) (*Handler, string) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		t.Fatalf("pragma: %v", err)
	}
	if err := infra.Migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	// Seed account + project + issue for FK constraints.
	now := "2026-01-01T00:00:00Z"
	db.Exec(`INSERT INTO accounts (id, name, email, created_at, updated_at) VALUES ('acct-1', 'test', 'test@test.com', ?, ?)`, now, now)
	db.Exec(`INSERT INTO projects (id, account_id, name, base_branch, created_at, updated_at) VALUES ('proj-1', 'acct-1', 'test-project', 'main', ?, ?)`, now, now)
	db.Exec(`INSERT INTO internal_issues (id, project_id, title, status, priority, labels, created_at, updated_at, source) VALUES ('iss-1', 'proj-1', 'Test issue', 'todo', 'medium', '[]', ?, ?, 'manual')`, now, now)

	issueRepo := sqlitebuiltinissue.New(db)
	commentRepo := sqlitebuiltinissue.NewCommentRepository(db)

	h := NewHandler(Config{
		CommentRepo: commentRepo,
		IssueRepo:   issueRepo,
		Logger:      &nopLogger{},
	})
	t.Cleanup(func() { db.Close() })
	return h, "iss-1"
}

func post(h http.HandlerFunc, path string, body any, pathValues map[string]string) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest("POST", path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range pathValues {
		req.SetPathValue(k, v)
	}
	w := httptest.NewRecorder()
	h(w, req)
	return w
}

func get(h http.HandlerFunc, path string, pathValues map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", path, nil)
	for k, v := range pathValues {
		req.SetPathValue(k, v)
	}
	w := httptest.NewRecorder()
	h(w, req)
	return w
}

func TestIntegrationAddListGetReplies(t *testing.T) {
	h, issueID := setupTestHandler(t)
	pv := map[string]string{"id": "proj-1", "issueId": issueID}

	// 1. Add a question
	w := post(h.Add, "/v1/projects/proj-1/issues/"+issueID+"/comments", AddCommentRequest{
		Author: "naoki",
		Role:   "agent",
		Kind:   "question",
		Body:   "What is the expected behavior?",
	}, pv)
	if w.Code != http.StatusCreated {
		t.Fatalf("add question: status=%d body=%s", w.Code, w.Body.String())
	}

	var question CommentResponse
	json.NewDecoder(w.Body).Decode(&question)
	if question.ID == "" {
		t.Fatal("question has no ID")
	}
	if question.Kind != "question" {
		t.Errorf("kind = %q, want %q", question.Kind, "question")
	}
	if question.Role != "agent" {
		t.Errorf("role = %q, want %q", question.Role, "agent")
	}

	// 2. Add an answer reply
	pvComment := map[string]string{"id": "proj-1", "issueId": issueID, "commentId": question.ID}
	w = post(h.Add, "/v1/projects/proj-1/issues/"+issueID+"/comments", AddCommentRequest{
		ParentID: question.ID,
		Author:   "human-dev",
		Role:     "human",
		Kind:     "answer",
		Body:     "It should return 200 with the updated record.",
	}, pv)
	if w.Code != http.StatusCreated {
		t.Fatalf("add answer: status=%d body=%s", w.Code, w.Body.String())
	}

	var answer CommentResponse
	json.NewDecoder(w.Body).Decode(&answer)
	if answer.ParentID != question.ID {
		t.Errorf("parent_id = %q, want %q", answer.ParentID, question.ID)
	}

	// 3. List all comments on the issue
	w = get(h.List, "/v1/projects/proj-1/issues/"+issueID+"/comments", pv)
	if w.Code != http.StatusOK {
		t.Fatalf("list: status=%d body=%s", w.Code, w.Body.String())
	}
	var listed ListCommentsResponse
	json.NewDecoder(w.Body).Decode(&listed)
	if len(listed.Comments) != 2 {
		t.Errorf("got %d comments, want 2", len(listed.Comments))
	}

	// 4. Filter by kind=question
	w = get(h.List, "/v1/projects/proj-1/issues/"+issueID+"/comments?kind=question", pv)
	if w.Code != http.StatusOK {
		t.Fatalf("list questions: status=%d body=%s", w.Code, w.Body.String())
	}
	var questions ListCommentsResponse
	json.NewDecoder(w.Body).Decode(&questions)
	if len(questions.Comments) != 1 {
		t.Errorf("got %d questions, want 1", len(questions.Comments))
	}

	// 5. Get single comment
	w = get(h.Get, "/v1/projects/proj-1/issues/"+issueID+"/comments/"+question.ID, pvComment)
	if w.Code != http.StatusOK {
		t.Fatalf("get: status=%d body=%s", w.Code, w.Body.String())
	}
	var got CommentResponse
	json.NewDecoder(w.Body).Decode(&got)
	if got.Body != "What is the expected behavior?" {
		t.Errorf("body = %q", got.Body)
	}

	// 6. List replies to the question
	w = get(h.Replies, "/v1/projects/proj-1/issues/"+issueID+"/comments/"+question.ID+"/replies", pvComment)
	if w.Code != http.StatusOK {
		t.Fatalf("replies: status=%d body=%s", w.Code, w.Body.String())
	}
	var replies ListCommentsResponse
	json.NewDecoder(w.Body).Decode(&replies)
	if len(replies.Comments) != 1 {
		t.Errorf("got %d replies, want 1", len(replies.Comments))
	}
	if replies.Comments[0].Kind != "answer" {
		t.Errorf("reply kind = %q, want %q", replies.Comments[0].Kind, "answer")
	}
}

func TestIntegrationAddCommentInvalidKind(t *testing.T) {
	h, issueID := setupTestHandler(t)
	pv := map[string]string{"id": "proj-1", "issueId": issueID}

	w := post(h.Add, "/v1/projects/proj-1/issues/"+issueID+"/comments", AddCommentRequest{
		Author: "naoki",
		Role:   "agent",
		Kind:   "rant",
		Body:   "This should fail",
	}, pv)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestIntegrationAddCommentMissingBody(t *testing.T) {
	h, issueID := setupTestHandler(t)
	pv := map[string]string{"id": "proj-1", "issueId": issueID}

	w := post(h.Add, "/v1/projects/proj-1/issues/"+issueID+"/comments", AddCommentRequest{
		Author: "naoki",
		Role:   "agent",
		Kind:   "comment",
	}, pv)
	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
}

func TestIntegrationGetCommentNotFound(t *testing.T) {
	h, issueID := setupTestHandler(t)
	pv := map[string]string{"id": "proj-1", "issueId": issueID, "commentId": "nope"}

	w := get(h.Get, "/v1/projects/proj-1/issues/"+issueID+"/comments/nope", pv)
	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}
