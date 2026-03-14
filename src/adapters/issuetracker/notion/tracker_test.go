package notion

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"naokiagents/core/domain/issue"
	notion "naokiagents/infrastructure/notion"
)

func testConfig() Config {
	cfg := DefaultConfig()
	cfg.DatabaseID = "db-123"
	cfg.AgentAssigneeValue = "agent-user-id"
	return cfg
}

func testPage(id, title, status, priority string) notion.Page {
	return notion.Page{
		ID:             id,
		LastEditedTime: time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC),
		Properties: map[string]notion.Property{
			"Name": {
				Type:  "title",
				Title: []notion.RichText{{PlainText: title}},
			},
			"Status": {
				Type:   "status",
				Status: &notion.SelectOption{Name: status},
			},
			"Priority": {
				Type:   "select",
				Select: &notion.SelectOption{Name: priority},
			},
			"Assignee": {
				Type:   "people",
				People: []notion.Person{{ID: "agent-user-id", Name: "Naoki Agent"}},
			},
		},
		URL: "https://notion.so/" + id,
	}
}

func TestFetchAssignedIssues(t *testing.T) {
	cfg := testConfig()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// GET /v1/blocks/{id}/children — fetch blocks when description property is empty
		if r.Method == http.MethodGet && (r.URL.Path == "/v1/blocks/page-1/children" || r.URL.Path == "/v1/blocks/page-1/children/") {
			json.NewEncoder(w).Encode(notion.BlocksResult{Results: nil, HasMore: false})
			return
		}
		var req notion.QueryDatabaseRequest
		json.NewDecoder(r.Body).Decode(&req)

		// Verify filter has assignee + status.
		if req.Filter == nil || len(req.Filter.And) != 2 {
			t.Errorf("expected 2 AND filters, got %+v", req.Filter)
		}

		json.NewEncoder(w).Encode(notion.QueryResult{
			Results: []notion.Page{testPage("page-1", "Fix bug", "Backlog", "High")},
			HasMore: false,
		})
	}))
	defer srv.Close()

	client := notion.NewClient(notion.Config{Token: "tok", BaseURL: srv.URL})
	tracker := NewTracker(client, cfg)

	issues, err := tracker.FetchAssignedIssues(context.Background(), "agent-user-id")
	if err != nil {
		t.Fatalf("FetchAssignedIssues: %v", err)
	}

	// 2 processable statuses × 1 page each, but same page deduped.
	if len(issues) < 1 {
		t.Fatal("expected at least 1 issue")
	}

	iss := issues[0]
	if iss.ExternalID != "page-1" {
		t.Errorf("ExternalID = %q", iss.ExternalID)
	}
	if iss.Title != "Fix bug" {
		t.Errorf("Title = %q", iss.Title)
	}
	if iss.Priority != issue.PriorityHigh {
		t.Errorf("Priority = %v", iss.Priority)
	}
	if iss.Source != "notion" {
		t.Errorf("Source = %q", iss.Source)
	}
}

func TestGetIssueFullMapping(t *testing.T) {
	callNum := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callNum++
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/pages/page-1":
			json.NewEncoder(w).Encode(testPage("page-1", "Implement feature", "To Do", "Urgent"))

		case r.Method == http.MethodGet && r.URL.Path == "/v1/blocks/page-1/children":
			json.NewEncoder(w).Encode(notion.BlocksResult{
				Results: []notion.Block{
					{Type: "heading_1", Heading1: &notion.HeadingBlock{RichText: []notion.RichText{{PlainText: "Overview"}}}},
					{Type: "paragraph", Paragraph: &notion.ParagraphBlock{RichText: []notion.RichText{{PlainText: "This is the description."}}}},
					{Type: "code", Code: &notion.CodeBlock{Language: "go", RichText: []notion.RichText{{PlainText: "fmt.Println(\"hello\")"}}}},
					{Type: "bulleted_list_item", BulletedListItem: &notion.ListItemBlock{RichText: []notion.RichText{{PlainText: "Item one"}}}},
					{Type: "numbered_list_item", NumberedListItem: &notion.ListItemBlock{RichText: []notion.RichText{{PlainText: "Step one"}}}},
				},
				HasMore: false,
			})

		case r.Method == http.MethodGet && r.URL.Path == "/v1/comments":
			json.NewEncoder(w).Encode(notion.CommentsResult{
				Results: []notion.Comment{
					{
						ID:          "comment-1",
						RichText:    []notion.RichText{{PlainText: "Please prioritize this."}},
						CreatedTime: time.Date(2026, 3, 9, 10, 0, 0, 0, time.UTC),
						CreatedBy:   notion.Person{ID: "user-1", Name: "Alice"},
					},
				},
				HasMore: false,
			})
		}
	}))
	defer srv.Close()

	cfg := testConfig()
	client := notion.NewClient(notion.Config{Token: "tok", BaseURL: srv.URL})
	tracker := NewTracker(client, cfg)

	iss, err := tracker.GetIssue(context.Background(), "page-1")
	if err != nil {
		t.Fatalf("GetIssue: %v", err)
	}

	if iss.Title != "Implement feature" {
		t.Errorf("Title = %q", iss.Title)
	}
	if iss.Status != issue.StatusTodo {
		t.Errorf("Status = %q", iss.Status)
	}
	if iss.Priority != issue.PriorityUrgent {
		t.Errorf("Priority = %v", iss.Priority)
	}

	// Check description contains blocks.
	if iss.Description == "" {
		t.Fatal("Description is empty")
	}

	if len(iss.Comments) != 1 {
		t.Fatalf("Comments = %d, want 1", len(iss.Comments))
	}
	if iss.Comments[0].Author != "Alice" {
		t.Errorf("Comment author = %q", iss.Comments[0].Author)
	}
}

func TestBlocksToMarkdown(t *testing.T) {
	blocks := []notion.Block{
		{Type: "heading_1", Heading1: &notion.HeadingBlock{RichText: []notion.RichText{{PlainText: "Title"}}}},
		{Type: "paragraph", Paragraph: &notion.ParagraphBlock{RichText: []notion.RichText{{PlainText: "Some text."}}}},
		{Type: "heading_2", Heading2: &notion.HeadingBlock{RichText: []notion.RichText{{PlainText: "Subtitle"}}}},
		{Type: "code", Code: &notion.CodeBlock{Language: "python", RichText: []notion.RichText{{PlainText: "print('hi')"}}}},
		{Type: "bulleted_list_item", BulletedListItem: &notion.ListItemBlock{RichText: []notion.RichText{{PlainText: "bullet"}}}},
		{Type: "numbered_list_item", NumberedListItem: &notion.ListItemBlock{RichText: []notion.RichText{{PlainText: "step"}}}},
		{Type: "unknown_type"},
	}

	got := blocksToMarkdown(blocks)
	expected := "# Title\n\nSome text.\n\n## Subtitle\n\n```python\nprint('hi')\n```\n\n- bullet\n1. step"
	if got != expected {
		t.Errorf("blocksToMarkdown:\ngot:\n%s\n\nwant:\n%s", got, expected)
	}
}

func TestHasChanged(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(notion.Page{
			ID:             "page-1",
			LastEditedTime: time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC),
		})
	}))
	defer srv.Close()

	client := notion.NewClient(notion.Config{Token: "tok", BaseURL: srv.URL})
	tracker := NewTracker(client, testConfig())

	// Before last edit → changed.
	changed, err := tracker.HasChanged(context.Background(), "page-1", time.Date(2026, 3, 10, 11, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("HasChanged: %v", err)
	}
	if !changed {
		t.Error("expected changed=true")
	}

	// After last edit → not changed.
	changed, err = tracker.HasChanged(context.Background(), "page-1", time.Date(2026, 3, 10, 13, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("HasChanged: %v", err)
	}
	if changed {
		t.Error("expected changed=false")
	}
}

func TestAddComment(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		var req notion.CreateCommentRequest
		json.NewDecoder(r.Body).Decode(&req)
		if req.Parent.PageID != "page-1" {
			t.Errorf("parent = %q", req.Parent.PageID)
		}
		if len(req.RichText) != 1 || req.RichText[0].Text.Content != "Work started" {
			t.Errorf("rich_text = %+v", req.RichText)
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	client := notion.NewClient(notion.Config{Token: "tok", BaseURL: srv.URL})
	tracker := NewTracker(client, testConfig())

	err := tracker.AddComment(context.Background(), "page-1", "Work started")
	if err != nil {
		t.Fatalf("AddComment: %v", err)
	}
}

func TestMapStatusFallback(t *testing.T) {
	cfg := testConfig()
	if got := mapStatus("Unknown Status", cfg); got != issue.StatusBacklog {
		t.Errorf("mapStatus fallback = %q, want backlog", got)
	}
}

func TestMapPriorityFallback(t *testing.T) {
	cfg := testConfig()
	if got := mapPriority("Unknown", cfg); got != issue.PriorityMedium {
		t.Errorf("mapPriority fallback = %v, want medium", got)
	}
}
