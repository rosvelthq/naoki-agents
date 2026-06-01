package evaluate

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

// Command names a single repository to evaluate. Per-repo (not
// per-project) granularity is the natural unit: one repo → one
// NAOKIFILE → one image → one fingerprint.
type Command struct {
	interfaces.UseCaseBaseCommand

	RepoID string

	// Log is optional correlation logger (e.g. job_id + repository_id). Nil
	// falls back to the use case default from [NewUseCase].
	Log output.Logger
}

// Response stops at the image digest. Launching a job in the resolved
// image is a downstream ticket.
type Response struct {
	interfaces.UseCaseBaseResponse

	// Digest is the OCI digest of the now-available image.
	Digest output.Digest

	// ImageRef is the pullable registry reference after publish/cache hit,
	// when the image builder exposes one.
	ImageRef string

	// Fingerprint is the canonical content hash that served as the cache
	// key. Identical NAOKIFILE bytes produce the same fingerprint
	// regardless of whether they came from the blob or the database.
	Fingerprint string

	// Cached is true when the image already existed and the
	// build/verify/publish path was skipped.
	Cached bool

	// Origin tags the source of the NAOKIFILE bytes (repo blob vs.
	// database draft). The orchestrator may surface this to the user.
	Origin naokifile.Origin

	// Naokifile is the parsed, normalized representation that produced
	// Digest/Fingerprint. The smoke orchestrator consumes it for
	// IMAGE.WORKDIR + WORKFLOWS.{RUNTIME,SCRIPTS} without re-parsing.
	Naokifile naokifile.Naokifile
}
