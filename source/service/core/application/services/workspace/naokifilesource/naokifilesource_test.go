package naokifilesource

import (
	"context"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

func TestResolvePinnedDraftRequiresExactRevision(t *testing.T) {
	revisions := &sourceRevisions{revision: &naokifile.Revision{
		ID: "revision", SourceKind: naokifile.SourceKindDraft, NormalizedContent: []byte("draft"),
	}}
	svc := NewService(&sourceRepos{}, &sourceBlobs{}, revisions)
	got, err := svc.ResolvePinned(context.Background(), interfaces.NaokifileResolvePinnedRequest{
		Scope:  interfaces.NaokifileScope{OrganizationID: "org", ProjectID: "project", RepositoryID: "repo"},
		Source: interfaces.NaokifileSource{Kind: naokifile.SourceKindDraft, RevisionID: "revision"},
	})
	if err != nil {
		t.Fatalf("ResolvePinned() error = %v", err)
	}
	if string(got.Content) != "draft" || got.Revision == nil {
		t.Fatalf("ResolvePinned() = %#v", got)
	}
}

type sourceRevisions struct{ revision *naokifile.Revision }

func (s *sourceRevisions) Create(context.Context, naokifile.Revision) (*naokifile.Revision, error) {
	return nil, nil
}
func (s *sourceRevisions) Get(context.Context, string, string, string, string) (*naokifile.Revision, error) {
	return s.revision, nil
}
func (s *sourceRevisions) Decide(_ context.Context, r naokifile.Revision, _ naokifile.ProposalState) (*naokifile.Revision, error) {
	return &r, nil
}

type sourceRepos struct{}

func (*sourceRepos) GetByID(context.Context, string) (*vcs.Repository, error) {
	return &vcs.Repository{ID: "repo"}, nil
}
func (*sourceRepos) GetByInstallationAndRID(context.Context, string, int64) (*vcs.Repository, error) {
	return nil, nil
}
func (*sourceRepos) Upsert(context.Context, vcs.Repository) (*vcs.Repository, error) { return nil, nil }
func (*sourceRepos) ListByInstallation(context.Context, string) ([]vcs.Repository, error) {
	return nil, nil
}

type sourceBlobs struct{}

func (*sourceBlobs) Get(context.Context, vcs.Repository) (*output.NaokifileBlob, error) {
	return nil, nil
}
