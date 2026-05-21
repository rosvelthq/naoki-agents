package brave

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"naokiagents/service/core/ports/output"
)

func TestSearch_NormalizesAndDedups(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Subscription-Token") != "k" {
			t.Fatalf("missing api key header")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"web": {"results": [
				{"title":"A","url":"https://a.dev","description":"d1","extra_snippets":["s1","s2"],"page_age":"2026-01-01","thumbnail":{"src":"https://img"}},
				{"title":"A dup","url":"https://a.dev","description":"dup"},
				{"title":"B","url":"https://b.dev","description":"d2"}
			]}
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
	if got[0].Source != "brave" || got[0].Content == "" {
		t.Fatalf("unexpected first result: %+v", got[0])
	}
	if got[0].PublishedDate == nil || got[0].Thumbnail == nil {
		t.Fatalf("expected optional fields in first result")
	}
}
