package notion

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestAuthHeaders(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("Authorization = %q, want Bearer test-token", got)
		}
		if got := r.Header.Get("Notion-Version"); got != "2022-06-28" {
			t.Errorf("Notion-Version = %q, want 2022-06-28", got)
		}
		json.NewEncoder(w).Encode(Page{ID: "page-1"})
	}))
	defer srv.Close()

	c := NewClient(Config{Token: "test-token", BaseURL: srv.URL})
	_, err := c.GetPage(context.Background(), "page-1")
	if err != nil {
		t.Fatalf("GetPage: %v", err)
	}
}

func TestQueryDatabaseFilter(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/v1/databases/db-123/query" {
			t.Errorf("path = %s", r.URL.Path)
		}

		var req QueryDatabaseRequest
		json.NewDecoder(r.Body).Decode(&req)
		if req.Filter == nil || len(req.Filter.And) != 1 {
			t.Errorf("expected 1 AND filter, got %+v", req.Filter)
		}

		json.NewEncoder(w).Encode(QueryResult{
			Results: []Page{{ID: "page-1"}},
			HasMore: false,
		})
	}))
	defer srv.Close()

	c := NewClient(Config{Token: "tok", BaseURL: srv.URL})
	result, err := c.QueryDatabase(context.Background(), "db-123", QueryDatabaseRequest{
		Filter: &DatabaseFilter{
			And: []PropertyFilter{
				{Property: "Status", Status: &StatusFilter{Equals: "Todo"}},
			},
		},
	})
	if err != nil {
		t.Fatalf("QueryDatabase: %v", err)
	}
	if len(result.Results) != 1 || result.Results[0].ID != "page-1" {
		t.Errorf("unexpected results: %+v", result.Results)
	}
}

func TestRetryOn429(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n <= 2 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte(`{"status":429,"code":"rate_limited","message":"rate limited"}`))
			return
		}
		json.NewEncoder(w).Encode(Page{ID: "page-1"})
	}))
	defer srv.Close()

	c := NewClient(Config{Token: "tok", BaseURL: srv.URL, MaxRetries: 3})
	_, err := c.GetPage(context.Background(), "page-1")
	if err != nil {
		t.Fatalf("expected success after retry, got: %v", err)
	}
	if got := attempts.Load(); got != 3 {
		t.Errorf("attempts = %d, want 3", got)
	}
}

func TestPagination(t *testing.T) {
	call := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call++
		switch call {
		case 1:
			cursor := "cursor-2"
			json.NewEncoder(w).Encode(BlocksResult{
				Results:    []Block{{ID: "b1", Type: "paragraph"}},
				HasMore:    true,
				NextCursor: &cursor,
			})
		case 2:
			json.NewEncoder(w).Encode(BlocksResult{
				Results: []Block{{ID: "b2", Type: "paragraph"}},
				HasMore: false,
			})
		}
	}))
	defer srv.Close()

	c := NewClient(Config{Token: "tok", BaseURL: srv.URL})
	blocks, err := Paginate(context.Background(), func(ctx context.Context, cursor *string) ([]Block, bool, *string, error) {
		result, err := c.GetBlocks(ctx, "page-1", cursor)
		if err != nil {
			return nil, false, nil, err
		}
		return result.Results, result.HasMore, result.NextCursor, nil
	})
	if err != nil {
		t.Fatalf("Paginate: %v", err)
	}
	if len(blocks) != 2 {
		t.Errorf("got %d blocks, want 2", len(blocks))
	}
}

func TestCreateComment(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		var req CreateCommentRequest
		json.NewDecoder(r.Body).Decode(&req)
		if req.Parent.PageID != "page-1" {
			t.Errorf("parent page_id = %q", req.Parent.PageID)
		}
		if len(req.RichText) != 1 || req.RichText[0].Text.Content != "hello" {
			t.Errorf("rich_text = %+v", req.RichText)
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	c := NewClient(Config{Token: "tok", BaseURL: srv.URL})
	err := c.CreateComment(context.Background(), "page-1", []RichText{
		{Type: "text", Text: &TextContent{Content: "hello"}},
	})
	if err != nil {
		t.Fatalf("CreateComment: %v", err)
	}
}

func TestAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(APIError{
			Status:  400,
			Code:    "validation_error",
			Message: "invalid input",
		})
	}))
	defer srv.Close()

	c := NewClient(Config{Token: "tok", BaseURL: srv.URL})
	_, err := c.GetPage(context.Background(), "bad")
	if err == nil {
		t.Fatal("expected error")
	}
	want := "notion: API error 400: invalid input (validation_error)"
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
}
