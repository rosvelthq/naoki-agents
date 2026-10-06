package output

import (
	"context"
	"io"
	"time"

	"naokiagents/service/core/domain/naokifile"
)

// ImageSmoker runs a freshly-published image against a real clone of
// the target repository to validate that the image actually works for
// this project — closing the loop between "NAOKIFILE looks good" and
// "image works for this repo".
//
// Smoke is a separate phase from IMAGE.VERIFY: VERIFY runs repo-less
// (image-internal sanity), smoke runs with the cloned workspace and
// resolved WORKFLOWS.ENVIRONMENT variables (including sensitive rows). The adapter
// (Docker / ECS); the production target is ECS, but tests use a
// fake.
//
// Spec: .context/plan/IP-184/16-runtime-smoke-phase.md
type ImageSmoker interface {
	Smoke(ctx context.Context, in SmokeInput) (SmokeResult, error)
}

// SmokeInput bundles everything the smoker needs to launch a single
// project-level smoke run. The caller (smoke_repo_image usecase) is
// responsible for resolving WORKFLOWS.ENVIRONMENT.VARIABLES (including
// sensitive rows) via the projects runtime resolver before calling.
type SmokeInput struct {
	// Digest is the manifest digest label (e.g. "sha256:abc…") for logs
	// and persistence. Prefer [SmokeInput.ImageRef] for the runtime pull.
	Digest string

	// ImageRef is the canonical pull reference (registry host + path +
	// @sha256:…). When empty, smokers fall back to [SmokeInput.Digest]
	// (legacy stub-only flows).
	ImageRef string

	// RepoTar streams a tar of the repository workspace (legacy / unit tests).
	// Prefer [SmokeInput.RepoArchiveURL] in production so the API never buffers
	// the archive. When RepoArchiveURL is set, RepoTar is ignored.
	RepoTar io.Reader

	// RepoArchiveURL is a short-lived HTTPS URL for a gzipped-tar snapshot
	// (no .git). The smoker downloads it inside the environment with curl|tar.
	// Must not be logged verbatim.
	RepoArchiveURL string

	// WorkDir is ignored for mounting: the smoker always binds the unpacked
	// repository at "/workspace", matching EXEC. Empty is fine; any other
	// value is rejected so smoke cannot drift from execution.
	WorkDir string

	// Scheduler carries CPU / MEMORY / TIMEOUT hints (merged WORKFLOWS ENVIRONMENT).
	Scheduler naokifile.Environment

	// ResolvedEnv is WORKFLOWS ENVIRONMENT VARIABLES with interpolation applied.
	ResolvedEnv map[string]string

	// ResolvedSecrets maps sensitive variable name → cleartext (from
	// wsp_variables / overlays decrypt). Layered over ResolvedEnv at smoke.
	ResolvedSecrets map[string]string

	// Setup is WORKFLOWS.SCRIPTS.SETUP.
	Setup naokifile.Script

	// Smoke is the configured smoke entry script (e.g. WORKFLOWS.SCRIPTS.CHECK).
	Smoke naokifile.Script

	// Run is WORKFLOWS.SCRIPTS.RUN. When non-empty, smoke starts it and waits
	// for a wildcard listener on Port.
	Run naokifile.Script

	// Port is the image's primary container port.
	Port int

	// RunProbeTimeout caps how long smoke waits for RUN to listen. Zero uses
	// the adapter default.
	RunProbeTimeout time.Duration

	// Timeout is the hard wall-clock cap for the entire smoke run
	// (SETUP + smoke entry + RUN probe combined). The caller derives this from
	// RUNTIME.TIMEOUT, falling back to a default. The smoker may
	// clamp further.
	Timeout time.Duration
}

// SmokeResult is the captured outcome of one smoke run.
type SmokeResult struct {
	// ExitCode is the exit status of the failing step, or 0 on
	// success.
	ExitCode int

	// LogTail holds the last ~16KiB of combined stdout/stderr across
	// SETUP and the smoke entry. Truncation is the adapter's choice.
	LogTail string

	// Failed names which workflow broke ("SETUP", "SMOKE", or "RUN").
	// Empty on success.
	Failed string

	// FailedStep and FailedCommand identify a failed shell-script action.
	// FailedStep is one-based. FailedCommand is capped at 300 characters.
	FailedStep    int
	FailedCommand string

	// Message explains failures that are not a regular non-zero shell step,
	// such as RUN exiting or binding the wrong address.
	Message string

	// Duration is the wall-clock time the smoke run consumed, including RUN
	// readiness probing when configured.
	Duration time.Duration
}

// Smoker adapters reuse [ErrRuntimeUnavailable] (declared in
// environments.go) to signal "runtime backend unreachable" — the
// worker promotes that to crash-class so the queue retries the whole
// job rather than burning the agentic budget on infra hiccups.
