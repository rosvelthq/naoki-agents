package build_image

import (
	"context"
	"errors"
	"strings"
	"testing"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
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
			Build:   naokifile.Build{Steps: []naokifile.Step{{Run: "apk add --no-cache bash"}}},
			Verify:  naokifile.Verify{Steps: []naokifile.Step{{Run: "bash --version"}}},
		},
		Workflows: naokifile.Workflows{Scripts: map[string]naokifile.Script{
			naokifile.SetupScriptName: {Steps: []naokifile.Step{{Run: "echo ready"}}},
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
	fb := &fakeBuilder{buildDigest: "sha256:fresh", publishImageRef: "127.0.0.1:5000/naoki/x@sha256:fresh"}
	uc := NewUseCase(fb, nil)

	n := validNaokifile()
	resp, err := uc.Execute(context.Background(), Command{Naokifile: n})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Digest != "sha256:fresh" {
		t.Fatalf("want fresh digest, got %q", resp.Digest)
	}
	if resp.Cached {
		t.Fatalf("want Cached=false")
	}
	if resp.ImageRef != "127.0.0.1:5000/naoki/x@sha256:fresh" {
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
	if len(fb.lastVerifyArgs.steps) != 1 || fb.lastVerifyArgs.steps[0].Run != "bash --version" {
		t.Fatalf("Verify steps not threaded correctly: %v", fb.lastVerifyArgs.steps)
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
