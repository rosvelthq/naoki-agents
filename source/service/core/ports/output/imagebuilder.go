package output

import (
	"context"

	"naokiagents/service/core/domain/naokifile"
)

// ImageBuilder is the runtime-agnostic contract for materializing a
// [naokifile.Image] into an OCI image. Implementations may shell out to
// buildah, drive Kaniko in CodeBuild, call a registry API, or run on
// ECS — the domain does not care.
//
// The fingerprint argument threaded through every method is the cache
// key produced by [naokifile.Fingerprint]. IMAGE.TAG is a human alias
// only and is never part of the cache identity.
type ImageBuilder interface {
	// Resolve looks up the fingerprint tag and returns its current pullable
	// manifest digest reference. Missing manifests return found=false and no
	// error; authentication, transport and other registry failures are errors.
	Resolve(ctx context.Context, fingerprint string) (ref string, found bool, err error)

	// Exists reports whether an image matching fingerprint is already
	// available in the backing registry/cache. The returned [Digest] is
	// the OCI digest of the existing image; it is empty when found is
	// false.
	//
	// When found is true, imageRef is the full pullable OCI reference
	// (e.g. host/repo@sha256:…) when the backing registry materialized one;
	// it may be empty when the implementation does not publish to pullable storage.
	Exists(ctx context.Context, fingerprint string) (digest Digest, imageRef string, found bool, err error)

	// Build materializes the image by running IMAGE.BUILD.STEPS in order
	// against IMAGE.BASE. The returned [Digest] is the OCI digest of the
	// produced (but not yet verified, not yet published) image.
	Build(ctx context.Context, img naokifile.Image, fingerprint string) (Digest, error)

	// Verify runs verify steps against the built image. Any step failure
	// means the image must not be published.
	Verify(ctx context.Context, d Digest, script naokifile.Script) error

	// Publish promotes a verified image so subsequent [ImageBuilder.Exists]
	// calls find it. fingerprint is the cache key; tag is a human alias
	// stamped alongside it for operator readability.
	//
	// The returned imageRef is the canonical pull reference after publish
	// (manifest digest), or empty when the implementation does not target
	// a real registry.
	Publish(ctx context.Context, d Digest, fingerprint string, tag string) (imageRef string, err error)
}

// Digest is an OCI digest, e.g. "sha256:abc...".
type Digest string
