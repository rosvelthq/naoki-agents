package smoke_repo_image

import (
	"context"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	wshelpers "naokiagents/service/core/application/usecases/workspace/helpers"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/ports/output"
)

// UseCase orchestrates the project-level smoke phase. Its single
// concerns: resolve the smoke entry from the NAOKIFILE, build the
// SmokeInput, call the smoker, persist the verdict.
type UseCase struct {
	smoker output.ImageSmoker
	builds output.RepoImageBuildRepository
	now    func() time.Time
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase wires the usecase. now defaults to time.Now when nil —
// tests inject a deterministic clock.
func NewUseCase(smoker output.ImageSmoker, builds output.RepoImageBuildRepository, now func() time.Time) *UseCase {
	if now == nil {
		now = time.Now
	}
	return &UseCase{smoker: smoker, builds: builds, now: now}
}

// Execute runs smoke against the freshly-published image.
//
// Failure modes:
//   - Empty SETUP and empty smoke entry → SmokeStatus=Skipped, no error,
//     no smoker invocation.
//   - Smoker returns [output.ErrRuntimeUnavailable] → propagate as-is
//     (crash-class for the worker).
//   - Smoker returns any other error → the verdict is recorded as
//     Failed and the error wraps [ErrSmokeFailed] so the worker can
//     route it to the propose loop.
//   - Smoker reports ExitCode != 0 → record Failed, return wrapped
//     [ErrSmokeFailed].
//   - Smoker reports ExitCode == 0 → record Passed, no error.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.BuildID == "" {
		return Response{}, fmt.Errorf("smoke_repo_image: build_id is required")
	}
	if strings.TrimSpace(cmd.Digest) == "" && strings.TrimSpace(cmd.ImageRef) == "" {
		return Response{}, fmt.Errorf("smoke_repo_image: digest or image_ref is required")
	}

	entry := strings.ToUpper(strings.TrimSpace(cmd.SmokeEntry))
	if entry == "" {
		entry = DefaultSmokeEntry
	}

	setup := stepsOrNil(cmd.Naokifile.Workflows.Scripts, naokifile.SetupScriptName)
	smoke := stepsOrNil(cmd.Naokifile.Workflows.Scripts, entry)

	if len(setup) == 0 && len(smoke) == 0 {
		// Nothing to run — record Skipped without invoking the smoker.
		now := u.now()
		if err := u.builds.UpdateSmoke(ctx, cmd.BuildID, repoimagebuild.SmokeUpdate{
			Status:     repoimagebuild.SmokeStatusSkipped,
			SmokedAt:   now,
			SkipReason: repoimagebuild.SkipReasonNoWorkflowScripts,
		}); err != nil {
			return Response{}, fmt.Errorf("smoke_repo_image: persist skipped: %w", err)
		}
		return Response{Status: repoimagebuild.SmokeStatusSkipped}, nil
	}

	timeout := resolveTimeout(cmd.Naokifile.Workflows.Runtime.Timeout)

	in := output.SmokeInput{
		Digest:          cmd.Digest,
		ImageRef:        cmd.ImageRef,
		RepoTar:         cmd.RepoTar,
		WorkDir:         wshelpers.PlatformWorkspaceMount,
		Runtime:         cmd.Naokifile.Workflows.Runtime,
		ResolvedEnv:     cmd.ResolvedEnv,
		ResolvedSecrets: cmd.ResolvedSecrets,
		Setup:           setup,
		Smoke:           smoke,
		Timeout:         timeout,
	}

	res, err := u.smoker.Smoke(ctx, in)
	if err != nil {
		// Crash-class signals (unreachable runtime, transport errors)
		// propagate without writing a verdict. The worker will retry the
		// whole job; recording a transient failure as a hard verdict
		// would poison the cache.
		return Response{}, err
	}

	now := u.now()
	if res.ExitCode == 0 {
		if perr := u.builds.UpdateSmoke(ctx, cmd.BuildID, repoimagebuild.SmokeUpdate{
			Status:     repoimagebuild.SmokeStatusPassed,
			ExitCode:   0,
			LogTail:    res.LogTail,
			DurationMs: int(res.Duration / time.Millisecond),
			SmokedAt:   now,
		}); perr != nil {
			return Response{}, fmt.Errorf("smoke_repo_image: persist passed: %w", perr)
		}
		return Response{
			Status:   repoimagebuild.SmokeStatusPassed,
			LogTail:  res.LogTail,
			Duration: res.Duration,
		}, nil
	}

	// Tool-class failure: the image ran, the project didn't pass.
	if perr := u.builds.UpdateSmoke(ctx, cmd.BuildID, repoimagebuild.SmokeUpdate{
		Status:     repoimagebuild.SmokeStatusFailed,
		FailedIn:   res.Failed,
		ExitCode:   res.ExitCode,
		LogTail:    res.LogTail,
		DurationMs: int(res.Duration / time.Millisecond),
		SmokedAt:   now,
	}); perr != nil {
		return Response{}, fmt.Errorf("smoke_repo_image: persist failed: %w", perr)
	}
	return Response{
		Status:   repoimagebuild.SmokeStatusFailed,
		FailedIn: res.Failed,
		ExitCode: res.ExitCode,
		LogTail:  res.LogTail,
		Duration: res.Duration,
	}, fmt.Errorf("%w: %s exit %d", ErrSmokeFailed, res.Failed, res.ExitCode)
}

func stepsOrNil(scripts map[string]naokifile.Script, name string) []naokifile.Step {
	if s, ok := scripts[name]; ok {
		return s.Steps
	}
	return nil
}

// resolveTimeout maps RUNTIME.TIMEOUT (a Go duration string per the
// spec) onto a smoke wall-clock cap, falling back to the default and
// clamping to MaxTimeout.
func resolveTimeout(raw string) time.Duration {
	if raw == "" {
		return DefaultTimeout
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return DefaultTimeout
	}
	if d > MaxTimeout {
		return MaxTimeout
	}
	return d
}
