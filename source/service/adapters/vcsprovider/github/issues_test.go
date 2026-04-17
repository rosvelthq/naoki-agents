package github

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	gh "github.com/google/go-github/v68/github"
	"naokiagents/service/core/domain/vcs"
)

// newTestProvider returns a Provider whose underlying *gh.Client points at
// the supplied test server. The token source is unused by Issues calls but is
// non-nil so accidental future use surfaces as a panic, not a misleading nil.
func newTestProvider(t *testing.T, handler http.Handler) (*Provider, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	client := gh.NewClient(nil)
	base, err := url.Parse(srv.URL + "/")
	if err != nil {
		t.Fatalf("parse base url: %v", err)
	}
	client.BaseURL = base

	p := newProvider(client, func(context.Context) (string, error) { return "test-token", nil })
	return p, srv
}

// ---------------------------------------------------------------------------
// mapIssue
// ---------------------------------------------------------------------------

func TestMapIssue_OpenWithLabels(t *testing.T) {
	in := &gh.Issue{
		Number: gh.Ptr(42),
		Title:  gh.Ptr("Title"),
		Body:   gh.Ptr("Body"),
		State:  gh.Ptr("open"),
		User:   &gh.User{Login: gh.Ptr("octo")},
		Labels: []*gh.Label{
			{Name: gh.Ptr("bug")},
			{Name: gh.Ptr("p1")},
			{Name: nil}, // dropped
		},
	}
	got := mapIssue(in)
	if got.State != vcs.IssueStateOpen {
		t.Errorf("state = %q, want OPEN", got.State)
	}
	if got.Author.Name != "octo" {
		t.Errorf("author = %q, want octo", got.Author.Name)
	}
	if len(got.Labels) != 2 || got.Labels[0] != "bug" || got.Labels[1] != "p1" {
		t.Errorf("labels = %v, want [bug p1]", got.Labels)
	}
}

func TestMapIssue_Closed(t *testing.T) {
	got := mapIssue(&gh.Issue{State: gh.Ptr("closed")})
	if got.State != vcs.IssueStateClosed {
		t.Errorf("state = %q, want CLOSED", got.State)
	}
}

func TestMapIssue_Nil(t *testing.T) {
	if got := mapIssue(nil); got != nil {
		t.Errorf("mapIssue(nil) = %v, want nil", got)
	}
}

func TestMapIssueComment_PopulatesAuthor(t *testing.T) {
	got := mapIssueComment(&gh.IssueComment{
		ID:   gh.Ptr(int64(7)),
		Body: gh.Ptr("hi"),
		User: &gh.User{Login: gh.Ptr("commenter")},
	})
	if got.ID != 7 || got.Body != "hi" || got.Author.Name != "commenter" {
		t.Errorf("comment = %+v", got)
	}
}

// ---------------------------------------------------------------------------
// GetIssue
// ---------------------------------------------------------------------------

func TestGetIssue_Open(t *testing.T) {
	p, _ := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/octo/nine/issues/42" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"number": 42,
			"title":  "T",
			"body":   "B",
			"state":  "open",
			"user":   map[string]any{"login": "octo"},
			"labels": []map[string]any{{"name": "bug"}},
		})
	}))
	got, err := p.GetIssue(context.Background(), "octo", "nine", 42)
	if err != nil {
		t.Fatalf("GetIssue: %v", err)
	}
	if got.Number != 42 || got.State != vcs.IssueStateOpen || got.Author.Name != "octo" || len(got.Labels) != 1 {
		t.Errorf("issue = %+v", got)
	}
}

func TestGetIssue_NotFound(t *testing.T) {
	p, _ := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"Not Found"}`))
	}))
	if _, err := p.GetIssue(context.Background(), "octo", "nine", 9999); err == nil {
		t.Fatal("expected error for 404")
	}
}

// ---------------------------------------------------------------------------
// ListIssueComments
// ---------------------------------------------------------------------------

func TestListIssueComments_Empty(t *testing.T) {
	p, _ := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	got, err := p.ListIssueComments(context.Background(), "octo", "nine", 42)
	if err != nil {
		t.Fatalf("ListIssueComments: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("len = %d, want 0", len(got))
	}
}

func TestListIssueComments_Multiple(t *testing.T) {
	p, _ := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/octo/nine/issues/42/comments" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": 1, "body": "first", "user": map[string]any{"login": "alice"}},
			{"id": 2, "body": "second", "user": map[string]any{"login": "bob"}},
		})
	}))
	got, err := p.ListIssueComments(context.Background(), "octo", "nine", 42)
	if err != nil {
		t.Fatalf("ListIssueComments: %v", err)
	}
	if len(got) != 2 || got[0].ID != 1 || got[1].Author.Name != "bob" {
		t.Errorf("got = %+v", got)
	}
}

// ---------------------------------------------------------------------------
// CreateIssueComment
// ---------------------------------------------------------------------------

func TestCreateIssueComment_Success(t *testing.T) {
	p, _ := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/repos/octo/nine/issues/42/comments" {
			t.Fatalf("req = %s %s", r.Method, r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"body":"hello"`) {
			t.Errorf("body = %s", body)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":   555,
			"body": "hello",
			"user": map[string]any{"login": "naoki-bot"},
		})
	}))
	got, err := p.CreateIssueComment(context.Background(), "octo", "nine", 42, "hello")
	if err != nil {
		t.Fatalf("CreateIssueComment: %v", err)
	}
	if got.ID != 555 || got.Body != "hello" || got.Author.Name != "naoki-bot" {
		t.Errorf("got = %+v", got)
	}
}

func TestCreateIssueComment_APIErrorPropagates(t *testing.T) {
	p, _ := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"message":"Validation Failed"}`))
	}))
	if _, err := p.CreateIssueComment(context.Background(), "octo", "nine", 42, ""); err == nil {
		t.Fatal("expected error")
	}
}
