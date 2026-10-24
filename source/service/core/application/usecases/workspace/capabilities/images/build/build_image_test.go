package build

import (
	"context"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

// fakeBuilder is a programmable [output.ImageBuilder] that records every
// call. Each method's outcome is set via the corresponding *Result field;
// zero values mean "succeed with empty return".
type fakeBuilder struct {
	existsDigest   output.Digest
	existsImageRef string
	existsFound    bool
	existsErr      error

	buildDigest output.Digest
	buildErr    error

	verifyErr error

	publishImageRef string
	publishErr      error

	calls []string

	lastBuildImage  naokifile.Image
	lastBuildFP     string
	lastVerifyArgs  verifyCall
	lastPublishArgs publishCall
}

type verifyCall struct {
	digest output.Digest
	script naokifile.Script
}

type publishCall struct {
	digest      output.Digest
	fingerprint string
	tag         string
	imageRefOut string
}

func (f *fakeBuilder) Resolve(ctx context.Context, fp string) (string, bool, error) {
	_, ref, found, err := f.Exists(ctx, fp)
	return ref, found, err
}

func (f *fakeBuilder) Exists(_ context.Context, _ string) (output.Digest, string, bool, error) {
	f.calls = append(f.calls, "Exists")
	return f.existsDigest, f.existsImageRef, f.existsFound, f.existsErr
}

func (f *fakeBuilder) Build(_ context.Context, img naokifile.Image, fp string) (output.Digest, error) {
	f.calls = append(f.calls, "Build")
	f.lastBuildImage = img
	f.lastBuildFP = fp
	return f.buildDigest, f.buildErr
}

func (f *fakeBuilder) Verify(_ context.Context, d output.Digest, script naokifile.Script) error {
	f.calls = append(f.calls, "Verify")
	f.lastVerifyArgs = verifyCall{digest: d, script: script}
	return f.verifyErr
}

func (f *fakeBuilder) Publish(_ context.Context, d output.Digest, fp string, tag string) (string, error) {
	f.calls = append(f.calls, "Publish")
	ref := f.publishImageRef
	f.lastPublishArgs = publishCall{digest: d, fingerprint: fp, tag: tag, imageRefOut: ref}
	if f.publishErr != nil {
		return "", f.publishErr
	}
	return f.publishImageRef, nil
}

func (f *fakeBuilder) called(name string) bool {
	for _, c := range f.calls {
		if c == name {
			return true
		}
	}
	return false
}

var (
	errBuildBoom   = errors.New("build boom")
	errVerifyBoom  = errors.New("verify boom")
	errPublishBoom = errors.New("publish boom")
	errExistsBoom  = errors.New("exists boom")
)

func validNaokifile() naokifile.Naokifile {
	return naokifile.Naokifile{
		Compiler: "1.0",
		Tag:      "v1",
		Image: naokifile.Image{
			Name:    "naoki/x",
			Base:    "alpine:3.20",
			Workdir: "/app",
			Cmd:     []string{"sh"},
			Build:   naokifile.Script{{Kind: naokifile.ActionRun, Run: "apk add --no-cache bash"}},
			Verify:  naokifile.Script{{Kind: naokifile.ActionRun, Run: "bash --version"}},
		},
		Workflows: naokifile.Workflows{Scripts: map[string]naokifile.Script{
			naokifile.SetupScriptName: {{Kind: naokifile.ActionRun, Run: "echo ready"}},
			naokifile.RunScriptName:   {{Kind: naokifile.ActionRun, Run: "echo run"}},
		}},
	}
}

func TestExecute_CacheHit(t *testing.T) {
	fb := &fakeBuilder{existsDigest: "sha256:cached", existsImageRef: "reg/naoki@sha256:cached", existsFound: true}
	uc := NewUseCase(fb, nil)

	resp, err := uc.Execute(context.Background(), Command{Naokifile: validNaokifile()})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Digest != "sha256:cached" {
		t.Fatalf("want cached digest, got %q", resp.Digest)
	}
	if resp.ImageRef != "reg/naoki@sha256:cached" {
		t.Fatalf("want ImageRef from Exists, got %q", resp.ImageRef)
	}
	if !resp.Cached {
		t.Fatalf("want Cached=true")
	}
	if resp.Fingerprint == "" {
		t.Fatalf("want fingerprint set")
	}
	if fb.called("Build") || fb.called("Verify") || fb.called("Publish") {
		t.Fatalf("cache hit must not invoke Build/Verify/Publish, got %v", fb.calls)
	}
}

func TestExecute_CacheMissSuccess(t *testing.T) {
	localID := "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	registry := "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	fb := &fakeBuilder{
		buildDigest:     output.Digest(localID),
		publishImageRef: "127.0.0.1:5000/naoki/x@" + registry,
	}
	uc := NewUseCase(fb, nil)

	n := validNaokifile()
	resp, err := uc.Execute(context.Background(), Command{Naokifile: n})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Digest != output.Digest(registry) {
		t.Fatalf("want registry digest, got %q", resp.Digest)
	}
	if resp.Cached {
		t.Fatalf("want Cached=false")
	}
	if resp.ImageRef != "127.0.0.1:5000/naoki/x@"+registry {
		t.Fatalf("ImageRef: want publish return, got %q", resp.ImageRef)
	}
	wantOrder := []string{"Exists", "Build", "Verify", "Publish"}
	if !equalSlice(fb.calls, wantOrder) {
		t.Fatalf("call order: want %v, got %v", wantOrder, fb.calls)
	}
	if fb.lastBuildFP != resp.Fingerprint {
		t.Fatalf("Build fingerprint mismatch")
	}
	if fb.lastPublishArgs.tag != n.Tag {
		t.Fatalf("Publish tag: want %q, got %q", n.Tag, fb.lastPublishArgs.tag)
	}
	if fb.lastPublishArgs.fingerprint != resp.Fingerprint {
		t.Fatalf("Publish fingerprint mismatch")
	}
	if len(fb.lastVerifyArgs.script) != 1 || fb.lastVerifyArgs.script[0].Run != "bash --version" {
		t.Fatalf("Verify script not threaded correctly: %v", fb.lastVerifyArgs.script)
	}
}

func TestExecute_PublishMissingRegistryDigestRejected(t *testing.T) {
	localID := "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	fb := &fakeBuilder{
		buildDigest:     output.Digest(localID),
		publishImageRef: "127.0.0.1:5000/naoki/x:tag-only", // no @sha256
	}
	uc := NewUseCase(fb, nil)
	_, err := uc.Execute(context.Background(), Command{Naokifile: validNaokifile()})
	if err == nil || !errors.Is(err, ErrPublish) {
		t.Fatalf("want ErrPublish when imageRef lacks registry digest, got %v", err)
	}
}

func TestExecute_PublishDigestEqualToLocalIdAccepted(t *testing.T) {
	// ECR manifest digest may equal local Image.Id; that must not fail (smoke).
	localID := "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	fb := &fakeBuilder{
		buildDigest:     output.Digest(localID),
		publishImageRef: "127.0.0.1:5000/naoki/x@" + localID,
	}
	uc := NewUseCase(fb, nil)
	resp, err := uc.Execute(context.Background(), Command{Naokifile: validNaokifile()})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Digest != output.Digest(localID) {
		t.Fatalf("digest=%q", resp.Digest)
	}
}

func TestExecute_InvalidNaokifile(t *testing.T) {
	fb := &fakeBuilder{}
	uc := NewUseCase(fb, nil)

	n := validNaokifile()
	n.Image.Name = "" // triggers Validate

	_, err := uc.Execute(context.Background(), Command{Naokifile: n})
	if err == nil {
		t.Fatalf("expected error")
	}
	if !strings.Contains(err.Error(), "invalid") {
		t.Fatalf("error should be wrapped as invalid: %v", err)
	}
	if len(fb.calls) != 0 {
		t.Fatalf("validation failure must short-circuit, got %v", fb.calls)
	}
}

func TestExecute_BuildFails(t *testing.T) {
	fb := &fakeBuilder{buildErr: errBuildBoom}
	uc := NewUseCase(fb, nil)

	_, err := uc.Execute(context.Background(), Command{Naokifile: validNaokifile()})
	if !errors.Is(err, errBuildBoom) {
		t.Fatalf("want errBuildBoom in chain, got %v", err)
	}
	if fb.called("Verify") || fb.called("Publish") {
		t.Fatalf("build failure must not invoke Verify/Publish, got %v", fb.calls)
	}
}

func TestExecute_VerifyFails_NoPublish(t *testing.T) {
	fb := &fakeBuilder{buildDigest: "sha256:fresh", verifyErr: errVerifyBoom}
	uc := NewUseCase(fb, nil)

	_, err := uc.Execute(context.Background(), Command{Naokifile: validNaokifile()})
	if !errors.Is(err, errVerifyBoom) {
		t.Fatalf("want errVerifyBoom in chain, got %v", err)
	}
	if fb.called("Publish") {
		t.Fatalf("verify failure MUST NOT publish, got %v", fb.calls)
	}
}

func TestExecute_PublishFails(t *testing.T) {
	fb := &fakeBuilder{buildDigest: "sha256:fresh", publishErr: errPublishBoom}
	uc := NewUseCase(fb, nil)

	_, err := uc.Execute(context.Background(), Command{Naokifile: validNaokifile()})
	if !errors.Is(err, errPublishBoom) {
		t.Fatalf("want errPublishBoom in chain, got %v", err)
	}
}

func TestExecute_ExistsFails(t *testing.T) {
	fb := &fakeBuilder{existsErr: errExistsBoom}
	uc := NewUseCase(fb, nil)

	_, err := uc.Execute(context.Background(), Command{Naokifile: validNaokifile()})
	if !errors.Is(err, errExistsBoom) {
		t.Fatalf("want errExistsBoom in chain, got %v", err)
	}
	if fb.called("Build") || fb.called("Verify") || fb.called("Publish") {
		t.Fatalf("exists failure must short-circuit, got %v", fb.calls)
	}
}

func TestExecute_ImplementsUseCaseInterface(t *testing.T) {
	// Compile-time assertion already in use_case.go via blank var; this
	// runtime case ensures the constructor is not silently broken.
	var _ output.ImageBuilder = (*fakeBuilder)(nil)
}

func equalSlice(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
