package naokifiledrafts

import (
	"context"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

func TestSaveCreatesImmutableRevisionAndCASHead(t *testing.T) {
	revisions := &draftRevisionRepo{}
	heads := &draftHeadRepo{}
	svc := NewService(draftParser{}, revisions, heads)

	got, err := svc.Save(context.Background(), interfaces.NaokifileSaveDraftRequest{
		Scope:      interfaces.NaokifileScope{OrganizationID: "org", ProjectID: "project", RepositoryID: "repo"},
		Content:    []byte("valid"),
		AuthorKind: naokifile.AuthorKindAccount,
		AuthorID:   "account",
	})
	if err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if got.Revision == nil || got.Revision.SourceKind != naokifile.SourceKindDraft {
		t.Fatalf("Save() revision = %#v", got.Revision)
	}
	if got.Head == nil || got.Head.HeadRevisionID != "revision-1" {
		t.Fatalf("Save() head = %#v", got.Head)
	}
}

type draftParser struct{}

func (draftParser) Parse(context.Context, []byte) (naokifile.ParseResult, error) {
	n := naokifile.Naokifile{
		Compiler: "v2", Tag: "test",
		Image: naokifile.Image{
			Name: "test", Base: "alpine", Workdir: "/workspace",
			Build: naokifile.Script{{Kind: naokifile.ActionRun, Run: "true"}},
		},
		Workflows: naokifile.Workflows{Scripts: map[string]naokifile.Script{
			naokifile.SetupScriptName: {{Kind: naokifile.ActionRun, Run: "true"}},
			naokifile.RunScriptName:   {{Kind: naokifile.ActionRun, Run: "true"}},
		}},
	}
	return naokifile.ParseResult{Naokifile: n, NormalizedBytes: []byte("normalized")}, nil
}
func (draftParser) Marshal(naokifile.Naokifile) ([]byte, error) { return nil, nil }

type draftRevisionRepo struct{}

func (*draftRevisionRepo) Create(_ context.Context, r naokifile.Revision) (*naokifile.Revision, error) {
	r.ID = "revision-1"
	return &r, nil
}
func (*draftRevisionRepo) Get(context.Context, string, string, string, string) (*naokifile.Revision, error) {
	return nil, nil
}
func (*draftRevisionRepo) Decide(_ context.Context, r naokifile.Revision, _ naokifile.ProposalState) (*naokifile.Revision, error) {
	return &r, nil
}

type draftHeadRepo struct{}

func (*draftHeadRepo) Get(context.Context, string, string, string) (*naokifile.Head, error) {
	return nil, nil
}
func (*draftHeadRepo) Set(_ context.Context, h naokifile.Head, _ int64) (*naokifile.Head, error) {
	h.Version = 1
	return &h, nil
}
func (*draftHeadRepo) Clear(context.Context, string, string, string, int64) (*naokifile.Head, error) {
	return nil, nil
}

var _ output.NaokifileParser = draftParser{}
