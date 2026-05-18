package smokeorch

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"testing"
	"time"

	naokifileeval "naokiagents/service/adapters/workers/naokifileevaluation"
	resolveenv "naokiagents/service/core/application/services/projects"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/application/usecases/workspace/smoke_image"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/projectenv"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

type fakeEnvs struct {
	list []projectenv.Env
}

func (f *fakeEnvs) ListByProject(context.Context, string) ([]projectenv.Env, error) {
	return f.list, nil
}
func (f *fakeEnvs) Upsert(context.Context, projectenv.Env) error { return nil }
func (f *fakeEnvs) Delete(context.Context, string, string) error { return nil }

type fakeBuilds struct {
	row        *repoimagebuild.Build
	update     repoimagebuild.SmokeUpdate
	updateID   string
	updateCall int
}

func (f *fakeBuilds) Upsert(context.Context, repoimagebuild.Build) (*repoimagebuild.Build, error) {
	return nil, nil
}
func (f *fakeBuilds) MarkSucceeded(context.Context, string, string) error { return nil }
func (f *fakeBuilds) MarkFailed(context.Context, string, string) error    { return nil }
func (f *fakeBuilds) GetLatest(context.Context, string) (*repoimagebuild.Build, error) {
	return nil, nil
}
func (f *fakeBuilds) GetByFingerprint(context.Context, string, string) (*repoimagebuild.Build, error) {
	return f.row, nil
}
func (f *fakeBuilds) UpdateSmoke(_ context.Context, id string, s repoimagebuild.SmokeUpdate) error {
	f.updateCall++
	f.updateID = id
	f.update = s
	return nil
}

type fakeSmoker struct {
	calls int
}

func (f *fakeSmoker) Smoke(context.Context, output.SmokeInput) (output.SmokeResult, error) {
	f.calls++
	return output.SmokeResult{ExitCode: 0}, nil
}

func makeTarGz(t *testing.T) io.ReadCloser {
	t.Helper()
	var tarBuf bytes.Buffer
	tw := tar.NewWriter(&tarBuf)
	if err := tw.WriteHeader(&tar.Header{Name: "owner-repo-sha/", Typeflag: tar.TypeDir, Mode: 0o755}); err != nil {
		t.Fatalf("tar dir: %v", err)
	}
	body := []byte("hello\n")
	if err := tw.WriteHeader(&tar.Header{
		Name: "owner-repo-sha/README.md", Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body)),
	}); err != nil {
		t.Fatalf("tar file header: %v", err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatalf("tar file write: %v", err)
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar close: %v", err)
	}

	var gzBuf bytes.Buffer
	gz := gzip.NewWriter(&gzBuf)
	if _, err := gz.Write(tarBuf.Bytes()); err != nil {
		t.Fatalf("gzip write: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	return io.NopCloser(bytes.NewReader(gzBuf.Bytes()))
}

func TestSmokeAfterBuild_UsesLinkDefaultBranchForTarball(t *testing.T) {
	builds := &fakeBuilds{row: &repoimagebuild.Build{ID: "b-1"}}
	smoker := &fakeSmoker{}
	smokeUC := smoke_repo_image.NewUseCase(smoker, builds, func() time.Time { return time.Unix(0, 0) })

	var gotRef string
	provider := &testutil.MockVCSProvider{
		TarballAtFn: func(_ context.Context, _, _, ref string) (io.ReadCloser, error) {
			gotRef = ref
			return makeTarGz(t), nil
		},
	}
	registry := &testutil.MockVCSProviderRegistry{
		ForInstallationFn: func(context.Context, string) (output.VCSProvider, error) { return provider, nil },
	}
	links := &testutil.MockVCSRepositoryLinkRepository{
		GetProjectIDByRepositoryIDFn: func(context.Context, string) (string, error) { return "p-1", nil },
		ListByProjectWithRepoFn: func(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
			return []vcs.RepositoryLinkWithRepo{{
				Link:       vcs.RepositoryLink{RepositoryID: "r-1", DefaultBranch: "release/2026"},
				Repository: vcs.Repository{ID: "r-1"},
			}}, nil
		},
	}
	repos := &testutil.MockVCSRepositoryRepository{
		GetByIDFn: func(context.Context, string) (*vcs.Repository, error) {
			return &vcs.Repository{
				ID: "r-1", FullName: "acme/repo", InstallationRID: "inst-rid", DefaultBranch: "repo-default",
			}, nil
		},
	}
	orch := New(repos, links, registry, &fakeEnvs{}, resolveenv.NewService(nil, nil, nil, nil, nil, nil), builds, smokeUC, nil, nil)

	_, err := orch.SmokeAfterBuild(context.Background(), naokifileeval.SmokeAfterBuildInput{
		RepositoryID: "r-1",
		Fingerprint:  "fp-1",
		Digest:       "sha256:abc",
		Naokifile:    naokifile.Naokifile{},
	})
	if err != nil {
		t.Fatalf("SmokeAfterBuild: %v", err)
	}
	if gotRef != "release/2026" {
		t.Fatalf("tarball ref = %q, want link default branch", gotRef)
	}
}

func TestSmokeAfterBuild_UnresolvedConfigIsStrictGate(t *testing.T) {
	builds := &fakeBuilds{row: &repoimagebuild.Build{ID: "b-1"}}
	smokeUC := smoke_repo_image.NewUseCase(&fakeSmoker{}, builds, func() time.Time { return time.Unix(0, 0) })

	tarballCalls := 0
	provider := &testutil.MockVCSProvider{
		TarballAtFn: func(context.Context, string, string, string) (io.ReadCloser, error) {
			tarballCalls++
			return nil, errors.New("should not fetch tarball on config gate")
		},
	}
	registry := &testutil.MockVCSProviderRegistry{
		ForInstallationFn: func(context.Context, string) (output.VCSProvider, error) { return provider, nil },
	}
	links := &testutil.MockVCSRepositoryLinkRepository{
		GetProjectIDByRepositoryIDFn: func(context.Context, string) (string, error) { return "p-1", nil },
		ListByProjectWithRepoFn: func(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
			return []vcs.RepositoryLinkWithRepo{{Link: vcs.RepositoryLink{RepositoryID: "r-1", DefaultBranch: "main"}, Repository: vcs.Repository{ID: "r-1"}}}, nil
		},
	}
	repos := &testutil.MockVCSRepositoryRepository{
		GetByIDFn: func(context.Context, string) (*vcs.Repository, error) {
			return &vcs.Repository{ID: "r-1", FullName: "acme/repo", InstallationRID: "inst-rid"}, nil
		},
	}
	orch := New(repos, links, registry, &fakeEnvs{}, resolveenv.NewService(nil, nil, nil, nil, nil, nil), builds, smokeUC, nil, nil)

	_, err := orch.SmokeAfterBuild(context.Background(), naokifileeval.SmokeAfterBuildInput{
		RepositoryID: "r-1",
		Fingerprint:  "fp-1",
		Digest:       "sha256:abc",
		Naokifile: naokifile.Naokifile{
			Workflows: naokifile.Workflows{
				Runtime: naokifile.Runtime{
					Envs:    map[string]string{"DB_URL": "${MISSING}"},
					Secrets: map[string]string{"API_KEY": "ref/api-key"},
				},
			},
		},
	})
	if !errors.Is(err, naokifileeval.ErrAwaitingConfiguration) {
		t.Fatalf("err = %v, want ErrAwaitingConfiguration", err)
	}
	if tarballCalls != 0 {
		t.Fatalf("tarball calls = %d, want 0", tarballCalls)
	}
	if builds.updateCall != 1 {
		t.Fatalf("smoke update calls = %d, want 1", builds.updateCall)
	}
	if builds.updateID != "b-1" {
		t.Fatalf("smoke update id = %q, want b-1", builds.updateID)
	}
	if builds.update.Status != repoimagebuild.SmokeStatusSkipped {
		t.Fatalf("smoke status = %s, want skipped", builds.update.Status)
	}
	if builds.update.SkipReason != repoimagebuild.SkipReasonAwaitingConfiguration {
		t.Fatalf("skip reason = %q, want awaiting_configuration", builds.update.SkipReason)
	}
}
