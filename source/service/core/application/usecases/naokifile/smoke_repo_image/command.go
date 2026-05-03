// Package smoke_repo_image runs the project-level smoke phase against
// a freshly-published image and persists the verdict on the matching
// `repo_image_builds` row.
//
// Spec: .context/plan/IP-184/16-runtime-smoke-phase.md
package smoke_repo_image

import (
	"errors"
	"io"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
)

// DefaultSmokeEntry is the WORKFLOWS.SCRIPTS entry name the worker
// invokes for smoke when the platform does not override it. CHECK is
// fast and deterministic — most projects already populate it for
// static checks, and even an unstubbed CHECK costs less than running
// a full TEST suite.
const DefaultSmokeEntry = "CHECK"

// DefaultTimeout is the wall-clock cap when neither the platform nor
// the NAOKIFILE specify one. Five minutes is enough for SETUP plus a
// CHECK pass on most projects.
const DefaultTimeout = 5 * time.Minute

// MaxTimeout caps RUNTIME.TIMEOUT at the smoker layer so a hostile
// or sloppy NAOKIFILE cannot tie up a worker indefinitely.
const MaxTimeout = 10 * time.Minute

// Command is the smoke usecase input. The worker builds it after
// build_image succeeds; tests build it directly.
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

	// RepoTar is the cloned workspace as a tar stream. The usecase
	// passes it through to the smoker port without inspection.
	RepoTar io.Reader

	// ResolvedEnv / ResolvedSecrets come from the resolve_runtime_env
	// usecase. Both are caller-provided to keep this usecase pure.
	ResolvedEnv     map[string]string
	ResolvedSecrets map[string]string
}

// Response is the persisted smoke verdict. Errors are reserved for
// crash-class failures (unreachable runtime, repository write errors);
// a non-zero ExitCode is *not* an error here — it's a recorded outcome.
type Response struct {
	interfaces.UseCaseBaseResult

	Status     repoimagebuild.SmokeStatus
	FailedIn   string
	ExitCode   int
	LogTail    string
	Duration   time.Duration
}

// ErrSmokeFailed is the typed error returned when smoke ran end-to-end
// but the project did not pass. The propose loop (step 18) routes it
// as SMOKE_FAILED feedback. The usecase wraps the underlying smoker
// result so the caller can still inspect it via [errors.As].
var ErrSmokeFailed = errors.New("smoke failed")
