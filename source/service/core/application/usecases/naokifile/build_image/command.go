package build_image

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

// Command is the input to [UseCase.Execute]. The caller is responsible
// for parsing — which input source produced the [naokifile.Naokifile]
// (file, API body, git blob) is not the usecase's concern.
type Command struct {
	interfaces.UseCaseBaseCommand
	Naokifile naokifile.Naokifile

	// Log is optional; nil uses the logger from [NewUseCase].
	Log output.Logger
}

// Response carries the OCI digest of the now-available image, whether
// it was reused from cache or freshly built.
type Response struct {
	interfaces.UseCaseBaseResult

	// Digest is the OCI digest of the image. Always populated on success.
	Digest output.Digest

	// ImageRef is the full pullable reference (host/repo@sha256:…) when the
	// builder published to registry-backed storage; empty for stub backends.
	ImageRef string

	// Fingerprint is the content hash that served as the cache key.
	Fingerprint string

	// Cached is true when [output.ImageBuilder.Exists] short-circuited the
	// build/verify/publish path.
	Cached bool
}
