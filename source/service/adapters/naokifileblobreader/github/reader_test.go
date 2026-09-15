package github

import (
	"context"
	"errors"
	"io"
	"testing"

	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

type stubProvider struct {
	files map[string][]byte
}

func (s *stubProvider) GetFileContent(_ context.Context, _, _, _, path string) ([]byte, error) {
	if b, ok := s.files[path]; ok {
		return b, nil
	}
	return nil, output.ErrFileNotFound
}

func (*stubProvider) GetDefaultBranch(context.Context, string, string) (string, error) {
	panic("unused")
}
func (*stubProvider) CreateBranch(context.Context, string, string, string, string) error {
	panic("unused")
}
func (*stubProvider) DeleteBranch(context.Context, string, string, string) error { panic("unused") }
func (*stubProvider) CompareBranches(context.Context, string, string, string, string) (int, int, error) {
	return 0, 0, nil
}
func (*stubProvider) GetLatestCommit(context.Context, string, string, string) (*vcs.Commit, error) {
	panic("unused")
}
func (*stubProvider) CreatePR(context.Context, string, string, vcs.CreatePRInput) (*vcs.PullRequest, error) {
	panic("unused")
}
func (*stubProvider) UpdatePR(context.Context, string, string, int, vcs.UpdatePRInput) error {
	panic("unused")
}
func (*stubProvider) MergePR(context.Context, string, string, int, vcs.MergeMethod) error {
	panic("unused")
}
func (*stubProvider) ClosePR(context.Context, string, string, int) error { panic("unused") }
func (*stubProvider) ListOpenPullRequests(context.Context, string, string, output.ListOpenPROpts) ([]vcs.PullRequest, error) {
	panic("unused")
}
func (*stubProvider) ListPRFiles(context.Context, string, string, int) ([]vcs.PRFile, error) {
	panic("unused")
}
func (*stubProvider) CreateReview(context.Context, string, string, int, vcs.CreateReviewInput) error {
	panic("unused")
}
func (*stubProvider) ListReviews(context.Context, string, string, int) ([]vcs.Review, error) {
	panic("unused")
}
func (*stubProvider) ReplyToReviewComment(context.Context, string, string, int, int64, string) error {
	panic("unused")
}
func (*stubProvider) GetIssue(context.Context, string, string, int) (*vcs.Issue, error) {
	panic("unused")
}
func (*stubProvider) ListIssueComments(context.Context, string, string, int) ([]vcs.IssueComment, error) {
	panic("unused")
}
func (*stubProvider) CreateIssueComment(context.Context, string, string, int, string) (*vcs.IssueComment, error) {
	panic("unused")
}
func (*stubProvider) CreateRepository(context.Context, string, vcs.CreateRepoInput) (*vcs.CreatedRepo, error) {
	panic("unused")
}
func (*stubProvider) GetPR(_ context.Context, _, _ string, _ int) (*vcs.PullRequest, error) {
	panic("unused")
}
func (*stubProvider) InstallationCloneURL(context.Context, string, string) (string, error) {
	panic("unused")
}
func (*stubProvider) ListTree(context.Context, string, string, string, string, bool) ([]vcs.TreeEntry, error) {
	panic("unused")
}
func (*stubProvider) TarballAt(context.Context, string, string, string) (io.ReadCloser, error) {
	panic("unused")
}
func (*stubProvider) ArchiveURLAt(context.Context, string, string, string) (string, error) { return "", nil }


type stubRegistry struct {
	provider output.VCSProvider
}

func (r *stubRegistry) ForInstallation(context.Context, string) (output.VCSProvider, error) {
	return r.provider, nil
}

func TestReader_Get_dotNaokiPath(t *testing.T) {
	t.Setenv("INTERNAL__DEV__SKIP_REPO_BLOB", "")
	prov := &stubProvider{files: map[string][]byte{
		".naoki/NAOKIFILE": []byte("from-dot-naoki"),
	}}
	r := NewReader(&stubRegistry{provider: prov})
	body, err := r.Get(context.Background(), vcs.Repository{
		InstallationRID: "inst-1",
		FullName:        "acme/app",
		DefaultBranch:   "main",
	})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if string(body) != "from-dot-naoki" {
		t.Fatalf("got %q want from-dot-naoki", body)
	}
}

func TestReader_Get_INTERNAL_DEV_SKIP_REPO_BLOB(t *testing.T) {
	t.Setenv("INTERNAL__DEV__SKIP_REPO_BLOB", "1")
	r := NewReader(nil)
	_, err := r.Get(context.Background(), vcs.Repository{InstallationRID: "1", FullName: "o/r"})
	if !errors.Is(err, output.ErrNaokifileBlobNotFound) {
		t.Fatalf("got %v want ErrNaokifileBlobNotFound", err)
	}
}
