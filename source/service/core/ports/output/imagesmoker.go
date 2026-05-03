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
// resolved RUNTIME envs/secrets. The adapter is runtime-agnostic
// (Docker / ECS); the production target is ECS, but tests use a
// fake.
//
// Spec: .context/plan/IP-184/16-runtime-smoke-phase.md
type ImageSmoker interface {
	Smoke(ctx context.Context, in SmokeInput) (SmokeResult, error)
}

// SmokeInput bundles everything the smoker needs to launch a single
// project-level smoke run. The caller (smoke_repo_image usecase) is
// responsible for resolving RUNTIME.{ENVS,SECRETS} via the project
// resolver before calling.
type SmokeInput struct {
	// Digest is the manifest digest label (e.g. "sha256:abc…") for logs
	// and persistence. Prefer [SmokeInput.ImageRef] for the runtime pull.
	Digest string

	// ImageRef is the canonical pull reference (registry host + path +
	// @sha256:…). When empty, smokers fall back to [SmokeInput.Digest]
	// (legacy stub-only flows).
	ImageRef string

	// RepoTar streams a tar of the cloned repository workspace. The
	// adapter writes it into [SmokeInput.WorkDir] before invoking
	// SETUP / smoke entry. Read-only is the adapter's responsibility;
	// the smoker writes nothing back to this reader.
	RepoTar io.Reader

	// WorkDir is ignored for mounting: the smoker always binds the unpacked
	// repository at "/workspace", matching EXEC. Empty is fine; any other
	// value is rejected so smoke cannot drift from execution.
	WorkDir string

	// Runtime carries CPU / MEMORY / TIMEOUT hints. The smoker treats
	// CPU and MEMORY as advisory and clamps TIMEOUT against its own
	// hard cap (see [SmokeInput.Timeout]).
	Runtime naokifile.Runtime

	// ResolvedEnv is RUNTIME.ENVS with interpolation already evaluated.
	ResolvedEnv map[string]string

	// ResolvedSecrets is RUNTIME.SECRETS resolved by the vault: name →
	// cleartext value. The smoker injects these as environment
	// variables alongside ResolvedEnv.
	ResolvedSecrets map[string]string

	// Setup is WORKFLOWS.SCRIPTS.SETUP. Always run first when present.
	Setup []naokifile.Step

	// Smoke is the configured smoke entry's steps (e.g.
	// WORKFLOWS.SCRIPTS.CHECK). May be empty — in which case smoke
	// runs SETUP only.
	Smoke []naokifile.Step

	// Timeout is the hard wall-clock cap for the entire smoke run
	// (SETUP + smoke entry combined). The caller derives this from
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

	// Failed names which workflow broke ("SETUP" or the smoke entry's
	// canonical name). Empty on success.
	Failed string

	// Duration is the wall-clock time the smoke run consumed.
	Duration time.Duration
}

// Smoker adapters reuse [ErrRuntimeUnavailable] (declared in
// containerruntime.go) to signal "runtime backend unreachable" — the
// worker promotes that to crash-class so the queue retries the whole
// job rather than burning the agentic budget on infra hiccups.
