package smoke

import (
	"context"
	"fmt"
	"strings"
	"time"

	wshelpers "naokiagents/service/core/application/usecases/workspace/library"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/ports/output"
)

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

	timeout := resolveTimeout(cmd.Naokifile.Workflows.Runtime)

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

// resolveTimeout maps WORKFLOWS.RUNTIME.TIMEOUT onto a smoke wall-clock
// cap (defaults via [naokifile.Runtime.WithDefaults]), clamped to MaxTimeout.
func resolveTimeout(rt naokifile.Runtime) time.Duration {
	d := rt.ResolvedTimeout()
	if d > MaxTimeout {
		return MaxTimeout
	}
	return d
}
