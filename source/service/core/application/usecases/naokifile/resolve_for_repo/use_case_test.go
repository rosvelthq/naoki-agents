package resolve_for_repo

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

const testRepoID = "repo-uuid-1"

func validRepo() *vcs.Repository {
	return &vcs.Repository{
		ID:             testRepoID,
		InstallationID: "inst-1",
		RepositoryRID:  42,
		FullName:       "acme/widgets",
		DefaultBranch:  "main",
	}
}

func TestExecute_BlobOnly(t *testing.T) {
	r := &fakeRepos{repo: validRepo()}
	b := &fakeBlobs{content: []byte("COMPILER: 1.0\n")}
	v := &fakeVirtuals{getErr: output.ErrNaokifileNotFound}
	uc := NewUseCase(r, b, v)

	resp, err := uc.Execute(context.Background(), Command{RepoID: testRepoID})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if string(resp.Content) != "COMPILER: 1.0\n" || resp.Origin != naokifile.OriginRepoBlob {
		t.Fatalf("want blob bytes + RepoBlob origin, got %q / %s", resp.Content, resp.Origin)
	}
	if resp.SupersededOrigin != nil {
		t.Fatalf("want SupersededOrigin nil when no draft exists, got %v", *resp.SupersededOrigin)
	}
}

func TestExecute_DBOnly(t *testing.T) {
	r := &fakeRepos{repo: validRepo()}
	b := &fakeBlobs{getErr: output.ErrNaokifileBlobNotFound}
	v := &fakeVirtuals{vn: output.VirtualNaokifile{
		RepoID: testRepoID, Content: []byte("COMPILER: 1.0\n# draft"),
	}}
	uc := NewUseCase(r, b, v)

	resp, err := uc.Execute(context.Background(), Command{RepoID: testRepoID})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if resp.Origin != naokifile.OriginDatabase {
		t.Fatalf("want Database origin, got %s", resp.Origin)
	}
	if string(resp.Content) != "COMPILER: 1.0\n# draft" {
		t.Fatalf("want draft bytes, got %q", resp.Content)
	}
}

func TestExecute_BothPresent_BlobWins(t *testing.T) {
	r := &fakeRepos{repo: validRepo()}
	b := &fakeBlobs{content: []byte("blob-bytes")}
	v := &fakeVirtuals{vn: output.VirtualNaokifile{
		RepoID: testRepoID, Content: []byte("draft-bytes"),
	}}
	uc := NewUseCase(r, b, v)

	resp, err := uc.Execute(context.Background(), Command{RepoID: testRepoID})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if string(resp.Content) != "blob-bytes" || resp.Origin != naokifile.OriginRepoBlob {
		t.Fatalf("want blob to win, got %q / %s", resp.Content, resp.Origin)
	}
	if resp.SupersededOrigin == nil || *resp.SupersededOrigin != naokifile.OriginDatabase {
		t.Fatalf("want SupersededOrigin=Database, got %v", resp.SupersededOrigin)
	}
}

func TestExecute_NeitherPresent(t *testing.T) {
	r := &fakeRepos{repo: validRepo()}
	b := &fakeBlobs{getErr: output.ErrNaokifileBlobNotFound}
	v := &fakeVirtuals{getErr: output.ErrNaokifileNotFound}
	uc := NewUseCase(r, b, v)

	_, err := uc.Execute(context.Background(), Command{RepoID: testRepoID})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestExecute_DBSupersededStillReturned(t *testing.T) {
	// Blob absent, DB record marked superseded — caller still gets the
	// bytes; deciding what to do about the supersede flag is the
	// caller's job, not the resolver's.
	now := time.Now()
	r := &fakeRepos{repo: validRepo()}
	b := &fakeBlobs{getErr: output.ErrNaokifileBlobNotFound}
	v := &fakeVirtuals{vn: output.VirtualNaokifile{
		RepoID: testRepoID, Content: []byte("draft"), SupersededAt: &now,
	}}
	uc := NewUseCase(r, b, v)

	resp, err := uc.Execute(context.Background(), Command{RepoID: testRepoID})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if string(resp.Content) != "draft" || resp.Origin != naokifile.OriginDatabase {
		t.Fatalf("want superseded draft bytes, got %q / %s", resp.Content, resp.Origin)
	}
}

func TestExecute_RepoMissing(t *testing.T) {
	r := &fakeRepos{repo: nil}
	uc := NewUseCase(r, &fakeBlobs{}, &fakeVirtuals{})
	_, err := uc.Execute(context.Background(), Command{RepoID: testRepoID})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound when repo unknown, got %v", err)
	}
}

func TestExecute_EmptyRepoID(t *testing.T) {
	uc := NewUseCase(&fakeRepos{}, &fakeBlobs{}, &fakeVirtuals{})
	_, err := uc.Execute(context.Background(), Command{RepoID: ""})
	if err == nil {
		t.Fatalf("want error on empty repo id")
	}
}

func TestExecute_SkipRepoBlobEnv_ShortCircuitsBlob(t *testing.T) {
	t.Setenv("NAOKI_SKIP_REPO_BLOB", "1")
	r := &fakeRepos{repo: validRepo()}
	b := &fakeBlobs{getErr: errors.New("blob reader must not be called")}
	v := &fakeVirtuals{vn: output.VirtualNaokifile{
		RepoID: testRepoID, Content: []byte("COMPILER: 1.0\n# draft"),
	}}
	uc := NewUseCase(r, b, v)

	resp, err := uc.Execute(context.Background(), Command{RepoID: testRepoID})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if resp.Origin != naokifile.OriginDatabase {
		t.Fatalf("want Database origin, got %s", resp.Origin)
	}
}

func TestExecute_BlobTransportError(t *testing.T) {
	// Non-NotFound error from the blob reader must propagate, not silently
	// fall back to the database draft.
	boom := errors.New("transport boom")
	r := &fakeRepos{repo: validRepo()}
	b := &fakeBlobs{getErr: boom}
	v := &fakeVirtuals{vn: output.VirtualNaokifile{Content: []byte("draft")}}
	uc := NewUseCase(r, b, v)

	_, err := uc.Execute(context.Background(), Command{RepoID: testRepoID})
	if !errors.Is(err, boom) {
		t.Fatalf("want transport error to propagate, got %v", err)
	}
}

// fakes

type fakeRepos struct {
	repo *vcs.Repository
	err  error
}

func (f *fakeRepos) GetByID(_ context.Context, _ string) (*vcs.Repository, error) {
	return f.repo, f.err
}
func (f *fakeRepos) GetByInstallationAndRID(context.Context, string, int64) (*vcs.Repository, error) {
	panic("unused")
}
func (f *fakeRepos) Upsert(context.Context, vcs.Repository) (*vcs.Repository, error) {
	panic("unused")
}
func (f *fakeRepos) ListByInstallation(context.Context, string) ([]vcs.Repository, error) {
	panic("unused")
}

type fakeBlobs struct {
	content []byte
	getErr  error
}

func (f *fakeBlobs) Get(_ context.Context, _ vcs.Repository) ([]byte, error) {
	return f.content, f.getErr
}

type fakeVirtuals struct {
	vn     output.VirtualNaokifile
	getErr error
}

func (f *fakeVirtuals) GetByRepoID(_ context.Context, _ string) (output.VirtualNaokifile, error) {
	return f.vn, f.getErr
}
func (f *fakeVirtuals) Upsert(context.Context, string, []byte) (output.VirtualNaokifile, error) {
	panic("unused")
}
func (f *fakeVirtuals) MarkSuperseded(context.Context, string) error { panic("unused") }
func (f *fakeVirtuals) Delete(context.Context, string) error         { panic("unused") }
