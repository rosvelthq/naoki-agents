// Package smoke_repo_image runs the project-level smoke phase against
// a freshly-published image and persists the verdict on the matching
// `repo_image_builds` row.
//
// Spec: .context/plan/IP-184/16-runtime-smoke-phase.md
package smoke

import (
	"io"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
)

// DefaultSmokeEntry is the WORKFLOWS.SCRIPTS entry name the worker
// invokes for smoke when the platform does not override it. CHECK is
// fast and deterministic — most projects already populate it for
// static checks, and even an unstubbed CHECK costs less than running
// a full TEST suite.
const DefaultSmokeEntry = "CHECK"

// MaxTimeout caps RUNTIME.TIMEOUT at the smoker layer so a hostile
// or sloppy NAOKIFILE cannot tie up a worker indefinitely. Must be
// >= [naokifile.DefaultRuntimeTimeout] (30m).
const MaxTimeout = 30 * time.Minute

// Command is built by the worker after build_image succeeds; tests
// build it directly.
type Command struct {
	interfaces.UseCaseBaseCommand

	// BuildID is the repo_image_builds row to update with the smoke
	// verdict. Required.
	BuildID string

	// RepositoryID + Fingerprint scope the smoke for logs and
	// idempotency. Required.
	RepositoryID string
	Fingerprint  string

	// Digest is the manifest digest for labels and persistence.
	Digest string

	// ImageRef is the runtime pull reference (OCI host/repo@sha256:…).
	// Empty falls back to [Digest].
	ImageRef string

	// Naokifile carries IMAGE.WORKDIR plus the SCRIPTS map; the
	// usecase pulls SETUP and the configured smoke entry from it.
	Naokifile naokifile.Naokifile

	// SmokeEntry is the SCRIPTS entry name the platform configured
	// (default: [DefaultSmokeEntry]). If the NAOKIFILE has no entry
	// by that name, the smoke phase runs SETUP only.
	SmokeEntry string

	// RepoTar is the workspace as a tar stream (tests / legacy). Prefer
	// [Command.RepoArchiveURL] so production smoke never buffers the archive
	// on the API host.
	RepoTar io.Reader

	// RepoArchiveURL is a short-lived gzipped-tar URL fetched inside the
	// smoke environment (no git clone, no .git). When set, RepoTar is ignored.
	RepoArchiveURL string

	// ResolvedEnv / ResolvedSecrets come from projects runtime resolve
	// (plaintext vs sensitive inject maps). Both are caller-provided.
	ResolvedEnv     map[string]string
	ResolvedSecrets map[string]string
}

// Response is the persisted smoke verdict. Errors are reserved for
// crash-class failures (unreachable runtime, repository write errors);
// a non-zero ExitCode is *not* an error here — it's a recorded outcome.
