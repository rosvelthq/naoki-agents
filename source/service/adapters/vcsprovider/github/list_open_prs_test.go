package github

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"naokiagents/service/core/ports/output"

	gh "github.com/google/go-github/v68/github"
)

func TestMapPullRequest_OpenPR(t *testing.T) {
	now := time.Date(2026, 6, 6, 12, 0, 0, 0, time.UTC)
	pr := &gh.PullRequest{
		Number:    gh.Ptr(42),
		Title:     gh.Ptr("exec"),
		State:     gh.Ptr("open"),
		Head:      &gh.PullRequestBranch{Ref: gh.Ptr("naoki/exec/t-1/1")},
		Base:      &gh.PullRequestBranch{Ref: gh.Ptr("main")},
		User:      &gh.User{Login: gh.Ptr("naoki-bot")},
		CreatedAt: &gh.Timestamp{Time: now},
		UpdatedAt: &gh.Timestamp{Time: now},
	}
	got := mapPullRequest(pr)
	if got == nil || got.Number != 42 || got.HeadBranch != "naoki/exec/t-1/1" {
		t.Fatalf("mapPullRequest() = %+v", got)
	}
}

func TestListOpenPullRequests_FiltersHeadPrefix(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/owner/repo/pulls", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("state") != "open" {
			t.Fatalf("state = %q, want open", r.URL.Query().Get("state"))
		}
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"number": 1, "state": "open", "head": map[string]any{"ref": "naoki/exec/a/1"}},
			{"number": 2, "state": "open", "head": map[string]any{"ref": "feature/foo"}},
		})
	})
	p, srv := newTestProvider(t, mux)
	defer srv.Close()

	got, err := p.ListOpenPullRequests(context.Background(), "owner", "repo", output.ListOpenPROpts{
		HeadBranchPrefix: "naoki/exec/",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Number != 1 {
		t.Fatalf("got %+v, want one naoki/exec PR", got)
	}
}
