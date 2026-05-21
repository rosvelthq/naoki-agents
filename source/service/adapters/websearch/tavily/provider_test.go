package tavily

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/core/ports/output"
)

func TestSearch_NormalizesAndDedups(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body["api_key"] != "k" || body["query"] != "go" {
			t.Fatalf("unexpected body: %#v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"results": [
				{"title":"A","url":"https://a.dev","content":"d1","score":0.9,"published_date":"2026-01-01"},
				{"title":"A dup","url":"https://a.dev","content":"dup","score":0.8},
				{"title":"B","url":"https://b.dev","content":"d2","score":0.7}
			]
		}`))
	}))
	defer srv.Close()

	p, err := New("k")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	p.baseURL = srv.URL

	got, err := p.Search(context.Background(), output.WebSearchInput{Query: "go", Count: 5})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(results) = %d, want 2", len(got))
	}
	if got[0].Source != "tavily" || got[0].Content == "" || got[0].Score == nil {
		t.Fatalf("unexpected first result: %+v", got[0])
	}
	if got[0].PublishedDate == nil {
		t.Fatalf("expected published date in first result")
	}
}
