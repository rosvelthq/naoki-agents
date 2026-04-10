package duckduckgo

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const ddgResultsHTML = `<!DOCTYPE html>
<html>
<body>
<div class="result">
  <a class="result__a" href="https://duckduckgo.com/l/?uddg=https%3A%2F%2Fexample.com%2Fgo">Go Testing Guide</a>
  <a class="result__snippet">A comprehensive guide to testing in Go.</a>
</div>
<div class="result">
  <a class="result__a" href="https://duckduckgo.com/l/?uddg=https%3A%2F%2Fexample.com%2Funit">Unit Test Patterns</a>
  <a class="result__snippet">Best practices for unit testing.</a>
</div>
<div class="result">
  <a class="result__a" href="https://duckduckgo.com/l/?uddg=https%3A%2F%2Fexample.com%2Ftdd">TDD in Go</a>
  <a class="result__snippet">Test-driven development with Go.</a>
</div>
</body>
</html>`

func TestSearchHandler_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		r.ParseForm()
		if got := r.FormValue("q"); got != "golang testing" {
			t.Errorf("expected query 'golang testing', got %s", got)
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(ddgResultsHTML))
	}))
	defer srv.Close()

	handler := newSearchHandler(srv.URL)
	args := json.RawMessage(`{"query": "golang testing", "count": 2}`)
	result, err := handler(context.Background(), args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(result, "Go Testing Guide") || !strings.Contains(result, "https://example.com/go") {
		t.Errorf("result missing expected content: %s", result)
	}
	// count=2, so TDD should not appear
	if strings.Contains(result, "TDD in Go") {
		t.Errorf("result should be limited to 2 entries: %s", result)
	}
}

func TestSearchHandler_EmptyQuery(t *testing.T) {
	handler := newSearchHandler("http://unused")
	args := json.RawMessage(`{"query": ""}`)
	_, err := handler(context.Background(), args)
	if err == nil {
		t.Fatal("expected error for empty query")
	}
}

func TestSearchHandler_NoResults(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`<html><body></body></html>`))
	}))
	defer srv.Close()

	handler := newSearchHandler(srv.URL)
	args := json.RawMessage(`{"query": "xyznonexistent"}`)
	result, err := handler(context.Background(), args)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != "No results found." {
		t.Errorf("expected 'No results found.', got %s", result)
	}
}

func TestSearchHandler_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte("service unavailable"))
	}))
	defer srv.Close()

	handler := newSearchHandler(srv.URL)
	args := json.RawMessage(`{"query": "test"}`)
	_, err := handler(context.Background(), args)
	if err == nil {
		t.Fatal("expected error for 503 response")
	}
}

func TestSearchHandler_URLExtraction(t *testing.T) {
	htmlWithRedirect := `<html><body>
		<div class="result">
			<a class="result__a" href="https://duckduckgo.com/l/?uddg=https%3A%2F%2Freal.example.com%2Fpage">Title</a>
			<a class="result__snippet">Description</a>
		</div>
	</body></html>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(htmlWithRedirect))
	}))
	defer srv.Close()

	handler := newSearchHandler(srv.URL)
	result, err := handler(context.Background(), json.RawMessage(`{"query": "test"}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(result, "https://real.example.com/page") {
		t.Errorf("expected extracted URL, got: %s", result)
	}
}

func TestProvider_Execute(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(ddgResultsHTML))
	}))
	defer srv.Close()

	p := &Provider{
		tool:    SearchDefinition(),
		handler: newSearchHandler(srv.URL),
	}

	result, err := p.Execute(context.Background(), "web_search", json.RawMessage(`{"query": "test"}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.Success {
		t.Fatalf("expected success, got error: %s", result.Error)
	}
	if !strings.Contains(result.Output, "Go Testing Guide") {
		t.Errorf("missing expected output: %s", result.Output)
	}
}

func TestProvider_UnknownTool(t *testing.T) {
	p := New()
	_, err := p.Execute(context.Background(), "unknown_tool", nil)
	if err == nil {
		t.Fatal("expected error for unknown tool")
	}
}

func TestProvider_ListTools(t *testing.T) {
	p := New()
	tools := p.ListTools()
	if len(tools) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(tools))
	}
	if tools[0].Name != "web_search" {
		t.Errorf("expected web_search, got %s", tools[0].Name)
	}
}
