package issues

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

func setupTestHandler(t *testing.T) (*Handler, *sql.DB) {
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

	// Seed account + project so FK constraints pass.
	now := "2026-01-01T00:00:00Z"
	db.Exec(`INSERT INTO accounts (id, name, email, created_at, updated_at) VALUES ('acct-1', 'test', 'test@test.com', ?, ?)`, now, now)
	db.Exec(`INSERT INTO projects (id, account_id, name, base_branch, created_at, updated_at) VALUES ('proj-1', 'acct-1', 'test-project', 'main', ?, ?)`, now, now)

	repo := sqlitebuiltinissue.New(db)
	h := NewHandler(Config{Repo: repo, Logger: &nopLogger{}})
	t.Cleanup(func() { db.Close() })
	return h, db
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

func do(method string, h http.HandlerFunc, path string, pathValues map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for k, v := range pathValues {
		req.SetPathValue(k, v)
	}
	w := httptest.NewRecorder()
	h(w, req)
	return w
}

func patch(h http.HandlerFunc, path string, body any, pathValues map[string]string) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	if body != nil {
		json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest("PATCH", path, &buf)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range pathValues {
		req.SetPathValue(k, v)
	}
	w := httptest.NewRecorder()
	h(w, req)
	return w
}

func TestIntegrationCreateListGetUpdateTransitionDelete(t *testing.T) {
	h, _ := setupTestHandler(t)
	pv := map[string]string{"id": "proj-1"}

	// 1. Create
	w := post(h.Create, "/v1/projects/proj-1/issues", CreateIssueRequest{
		Title:    "Integration test issue",
		Priority: "high",
		Labels:   []string{"integration"},
	}, pv)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: status=%d body=%s", w.Code, w.Body.String())
	}

	var created IssueResponse
	json.NewDecoder(w.Body).Decode(&created)
	if created.ID == "" {
		t.Fatal("created issue has no ID")
	}
	if created.Status != "backlog" {
		t.Errorf("status = %q, want backlog", created.Status)
	}

	issueID := created.ID
	pvIssue := map[string]string{"id": "proj-1", "issueId": issueID}

	// 2. List
	w = get(h.List, "/v1/projects/proj-1/issues", pv)
	if w.Code != http.StatusOK {
		t.Fatalf("list: status=%d body=%s", w.Code, w.Body.String())
	}
	var listed ListIssuesResponse
	json.NewDecoder(w.Body).Decode(&listed)
	if len(listed.Issues) != 1 {
		t.Fatalf("list: got %d issues, want 1", len(listed.Issues))
	}

	// 3. Get
	w = get(h.Get, "/v1/projects/proj-1/issues/"+issueID, pvIssue)
	if w.Code != http.StatusOK {
		t.Fatalf("get: status=%d body=%s", w.Code, w.Body.String())
	}
	var got IssueResponse
	json.NewDecoder(w.Body).Decode(&got)
	if got.Title != "Integration test issue" {
		t.Errorf("title = %q", got.Title)
	}

	// 4. Update
	newTitle := "Updated title"
	w = patch(h.Update, "/v1/projects/proj-1/issues/"+issueID, UpdateIssueRequest{
		Title: &newTitle,
	}, pvIssue)
	if w.Code != http.StatusOK {
		t.Fatalf("update: status=%d body=%s", w.Code, w.Body.String())
	}
	var updated IssueResponse
	json.NewDecoder(w.Body).Decode(&updated)
	if updated.Title != "Updated title" {
		t.Errorf("updated title = %q", updated.Title)
	}

	// 5. Transition: backlog → todo → in_progress → done
	for _, status := range []string{"todo", "in_progress", "done"} {
		w = post(h.Transition, "/v1/projects/proj-1/issues/"+issueID+"/transition", TransitionRequest{
			Status: status,
		}, pvIssue)
		if w.Code != http.StatusOK {
			t.Fatalf("transition to %s: status=%d body=%s", status, w.Code, w.Body.String())
		}
		var transitioned IssueResponse
		json.NewDecoder(w.Body).Decode(&transitioned)
		if transitioned.Status != status {
			t.Errorf("after transition: status = %q, want %q", transitioned.Status, status)
		}
	}

	// 6. Invalid backward transition
	w = post(h.Transition, "/v1/projects/proj-1/issues/"+issueID+"/transition", TransitionRequest{
		Status: "todo",
	}, pvIssue)
	if w.Code != http.StatusBadRequest {
		t.Errorf("backward transition: expected 400, got %d", w.Code)
	}

	// 7. Delete
	w = do("DELETE", h.Delete, "/v1/projects/proj-1/issues/"+issueID, pvIssue)
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete: status=%d body=%s", w.Code, w.Body.String())
	}

	// 8. Get after delete → 404
	w = get(h.Get, "/v1/projects/proj-1/issues/"+issueID, pvIssue)
	if w.Code != http.StatusNotFound {
		t.Errorf("get after delete: expected 404, got %d", w.Code)
	}
}

func TestIntegrationNextProcessable(t *testing.T) {
	h, _ := setupTestHandler(t)
	pv := map[string]string{"id": "proj-1"}

	// Empty queue
	w := get(h.Next, "/v1/projects/proj-1/issues/next", pv)
	if w.Code != http.StatusOK {
		t.Fatalf("next: status=%d", w.Code)
	}
	var empty NextIssueResponse
	json.NewDecoder(w.Body).Decode(&empty)
	if empty.Issue != nil {
		t.Error("expected nil issue for empty queue")
	}

	// Create two issues, transition both to todo
	for _, title := range []string{"Low prio", "High prio"} {
		priority := "low"
		if title == "High prio" {
			priority = "urgent"
		}
		w = post(h.Create, "/v1/projects/proj-1/issues", CreateIssueRequest{
			Title:    title,
			Priority: priority,
		}, pv)
		if w.Code != http.StatusCreated {
			t.Fatalf("create %s: %d", title, w.Code)
		}
		var created IssueResponse
		json.NewDecoder(w.Body).Decode(&created)

		pvIssue := map[string]string{"id": "proj-1", "issueId": created.ID}
		w = post(h.Transition, "/v1/projects/proj-1/issues/"+created.ID+"/transition",
			TransitionRequest{Status: "todo"}, pvIssue)
		if w.Code != http.StatusOK {
			t.Fatalf("transition: %d", w.Code)
		}
	}

	// Next should return the urgent one
	w = get(h.Next, "/v1/projects/proj-1/issues/next", pv)
	if w.Code != http.StatusOK {
		t.Fatalf("next: status=%d", w.Code)
	}
	var next NextIssueResponse
	json.NewDecoder(w.Body).Decode(&next)
	if next.Issue == nil {
		t.Fatal("expected an issue")
	}
	if next.Issue.Title != "High prio" {
		t.Errorf("next title = %q, want %q", next.Issue.Title, "High prio")
	}
}
