package brave

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSearchHandler_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Subscription-Token"); got != "test-key" {
			t.Errorf("expected API key test-key, got %s", got)
		}
		if got := r.URL.Query().Get("q"); got != "golang testing" {
			t.Errorf("expected query 'golang testing', got %s", got)
		}
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(braveResponse{
			Web: struct {
				Results []struct {
					Title       string `json:"title"`
					URL         string `json:"url"`
					Description string `json:"description"`
				} `json:"results"`
			}{
				Results: []struct {
					Title       string `json:"title"`
					URL         string `json:"url"`
					Description string `json:"description"`
				}{
					{Title: "Go Testing", URL: "https://example.com/go", Description: "A guide to testing in Go."},
					{Title: "Unit Tests", URL: "https://example.com/unit", Description: "Best practices."},
				},
			},
		})
	}))
	defer srv.Close()

	handler := newSearchHandler("test-key", srv.URL)
	args := json.RawMessage(`{"query": "golang testing", "count": 3}`)
	result, err := handler(context.Background(), args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(result, "Go Testing") || !strings.Contains(result, "https://example.com/go") {
		t.Errorf("result missing expected content: %s", result)
	}
}

func TestSearchHandler_EmptyQuery(t *testing.T) {
	handler := newSearchHandler("test-key", "http://unused")
	args := json.RawMessage(`{"query": ""}`)
	_, err := handler(context.Background(), args)
	if err == nil {
		t.Fatal("expected error for empty query")
	}
}

func TestSearchHandler_NoResults(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(braveResponse{})
	}))
	defer srv.Close()

	handler := newSearchHandler("test-key", srv.URL)
	args := json.RawMessage(`{"query": "xyznonexistent"}`)
	result, err := handler(context.Background(), args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != "No results found." {
		t.Errorf("expected 'No results found.', got %s", result)
	}
}

func TestSearchHandler_APIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error": "invalid key"}`))
	}))
	defer srv.Close()

	handler := newSearchHandler("bad-key", srv.URL)
	args := json.RawMessage(`{"query": "test"}`)
	_, err := handler(context.Background(), args)
	if err == nil {
		t.Fatal("expected error for 401 response")
	}
}

func TestProvider_Execute(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(braveResponse{
			Web: struct {
				Results []struct {
					Title       string `json:"title"`
					URL         string `json:"url"`
					Description string `json:"description"`
				} `json:"results"`
			}{
				Results: []struct {
					Title       string `json:"title"`
					URL         string `json:"url"`
					Description string `json:"description"`
				}{
					{Title: "Result", URL: "https://example.com", Description: "Desc"},
				},
			},
		})
	}))
	defer srv.Close()

	p := &Provider{
		tool:    SearchDefinition(),
		handler: newSearchHandler("key", srv.URL),
	}

	result, err := p.Execute(context.Background(), "web_search", json.RawMessage(`{"query": "test"}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Success {
		t.Fatalf("expected success, got error: %s", result.Error)
	}
	if !strings.Contains(result.Output, "Result") {
		t.Errorf("missing expected output: %s", result.Output)
	}
}

func TestProvider_UnknownTool(t *testing.T) {
	p := New("key")
	_, err := p.Execute(context.Background(), "unknown_tool", nil)
	if err == nil {
		t.Fatal("expected error for unknown tool")
	}
}

func TestProvider_ListTools(t *testing.T) {
	p := New("key")
	tools := p.ListTools()
	if len(tools) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(tools))
	}
	if tools[0].Name != "web_search" {
		t.Errorf("expected web_search, got %s", tools[0].Name)
	}
}
