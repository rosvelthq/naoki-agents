package build_image

import (
	"context"
	"errors"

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
	steps  []naokifile.Step
}

type publishCall struct {
	digest      output.Digest
	fingerprint string
	tag         string
	imageRefOut string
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

func (f *fakeBuilder) Verify(_ context.Context, d output.Digest, steps []naokifile.Step) error {
	f.calls = append(f.calls, "Verify")
	f.lastVerifyArgs = verifyCall{digest: d, steps: steps}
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
