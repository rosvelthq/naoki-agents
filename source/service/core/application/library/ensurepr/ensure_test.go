package ensurepr

import (
	"context"
	"testing"

	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

type fakeProvider struct {
	output.VCSProvider
	open    []vcs.PullRequest
	creates []vcs.CreatePRInput
	updates []int
}

func (f *fakeProvider) ListOpenPullRequests(context.Context, string, string, output.ListOpenPROpts) ([]vcs.PullRequest, error) {
	return f.open, nil
}

func (f *fakeProvider) CreatePR(_ context.Context, _, _ string, in vcs.CreatePRInput) (*vcs.PullRequest, error) {
	f.creates = append(f.creates, in)
	return &vcs.PullRequest{
		Number:     7,
		HTMLURL:    "https://github.com/acme/app/pull/7",
		HeadBranch: in.HeadBranch,
		BaseBranch: in.BaseBranch,
		Title:      in.Title,
		State:      vcs.PRStateOpen,
	}, nil
}

func (f *fakeProvider) UpdatePR(_ context.Context, _, _ string, num int, _ vcs.UpdatePRInput) error {
	f.updates = append(f.updates, num)
	return nil
}

func TestEnsure_CreatesWhenMissing(t *testing.T) {
	fp := &fakeProvider{}
	res, err := Ensure(context.Background(), fp, Input{
		Owner: "acme", Repo: "app",
		HeadBranch: "naoki/exec/t-1/1", BaseBranch: "main",
		Title: "[naoki] Demo", Body: "wip",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Created || res.Number != 7 {
		t.Fatalf("res = %+v", res)
	}
	if len(fp.creates) != 1 || fp.creates[0].HeadBranch != "naoki/exec/t-1/1" {
		t.Fatalf("creates = %+v", fp.creates)
	}
}

func TestEnsure_ReusesExisting(t *testing.T) {
	fp := &fakeProvider{open: []vcs.PullRequest{{
		Number: 3, HeadBranch: "naoki/exec/t-1/1", HTMLURL: "https://github.com/acme/app/pull/3",
	}}}
	res, err := Ensure(context.Background(), fp, Input{
		Owner: "acme", Repo: "app",
		HeadBranch: "naoki/exec/t-1/1", BaseBranch: "main",
		Title: "[naoki] Demo", Body: "updated",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Created || res.Number != 3 {
		t.Fatalf("res = %+v", res)
	}
	if len(fp.creates) != 0 {
		t.Fatalf("creates = %d", len(fp.creates))
	}
	if len(fp.updates) != 0 {
		t.Fatalf("updates = %v, want none on reuse", fp.updates)
	}
}
