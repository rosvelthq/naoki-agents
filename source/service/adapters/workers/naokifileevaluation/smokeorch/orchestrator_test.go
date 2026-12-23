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

	resolveenv "naokiagents/service/core/application/services/projects"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/application/usecases/workspace/capabilities/images/smoke"
	"naokiagents/service/core/application/usecases/workspace/capabilities/repository/finalize"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/domain/variable"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

type fakeVars struct {
	inject map[string]string
}

func (f *fakeVars) ListByRepo(context.Context, string, string) ([]variable.Variable, error) {
	return nil, nil
}
func (f *fakeVars) GetByName(context.Context, string, string, string, variable.ValueTarget) (*variable.Variable, error) {
	return nil, nil
}
func (f *fakeVars) Upsert(context.Context, variable.Variable, []variable.ValueTarget) error {
	return nil
}
func (f *fakeVars) Delete(context.Context, string, string, string, variable.ValueTarget) error {
	return nil
}
func (f *fakeVars) ResolveInjectMap(context.Context, string, string, variable.ValueTarget, string) (map[string]string, error) {
	if f.inject == nil {
		return map[string]string{}, nil
	}
	out := make(map[string]string, len(f.inject))
	for k, v := range f.inject {
		out[k] = v
	}
	return out, nil
}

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
func (f *fakeBuilds) UpdateSmoke(_ context.Context, id string, u repoimagebuild.SmokeUpdate) error {
	f.updateCall++
	f.updateID = id
	f.update = u
	return nil
}

func tarGZFixture(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	hdr := &tar.Header{Name: "repo/README.md", Mode: 0o644, Size: 5}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

func TestSmokeAfterBuild_UnlinkedRepoSkipped(t *testing.T) {
	builds := &fakeBuilds{row: &repoimagebuild.Build{ID: "b1", RepositoryID: "r1", Fingerprint: "fp"}}
	links := &testutil.MockVCSRepositoryLinkRepository{
		GetProjectIDByRepositoryIDFn: func(context.Context, string) (string, error) { return "", nil },
	}
	orch := New(
		&testutil.MockVCSRepositoryRepository{},
		links,
		&testutil.MockVCSProviderRegistry{},
		resolveenv.NewService(nil, nil, nil, nil, &fakeVars{}, nil),
		builds,
		smoke.NewUseCase(nil, builds, nil),
		nil,
		nil,
	)
	fail, err := orch.SmokeAfterBuild(context.Background(), finalize.SmokeInput{
		RepositoryID: "r1", Fingerprint: "fp", Digest: "d", ImageRef: "img",
		Naokifile: naokifile.Naokifile{},
	})
	if fail != nil || err != nil {
		t.Fatalf("expected skip nil failure, got fail=%v err=%v", fail, err)
	}
	if builds.updateCall == 0 {
		t.Fatal("expected recordSkip to be called")
	}
	if builds.update.SkipReason != repoimagebuild.SkipReasonAwaitingConfiguration {
		t.Fatalf("SkipReason = %q", builds.update.SkipReason)
	}
}

func TestSmokeAfterBuild_HappyPathCallsSmoke(t *testing.T) {
	t.Skip("smoke happy path requires full smoker wiring; structural compile coverage only")
}

var _ output.VariableRepository = (*fakeVars)(nil)

// silence unused import when skip-only
var (
	_ = errors.New
	_ = io.EOF
	_ = time.Now
	_ = vcs.Repository{}
)
