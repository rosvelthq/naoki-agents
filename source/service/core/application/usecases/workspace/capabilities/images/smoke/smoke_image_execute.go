package smoke

import (
	"context"
	"fmt"
	"strings"
	"time"

	smokelib "naokiagents/service/core/application/usecases/workspace/capabilities/images/smoke/library"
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

	setup := scriptOrNil(cmd.Naokifile.Workflows.Scripts, naokifile.SetupScriptName)
	smoke := scriptOrNil(cmd.Naokifile.Workflows.Scripts, entry)
	run := scriptOrNil(cmd.Naokifile.Workflows.Scripts, naokifile.RunScriptName)

	if len(setup) == 0 && len(smoke) == 0 && len(run) == 0 {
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

	wfEnv := cmd.Naokifile.MergedWorkflowsEnvironment()
	timeout := resolveTimeout(wfEnv)
	primaryPort, err := cmd.Naokifile.Image.PrimaryPort()
	if err != nil {
		return Response{}, fmt.Errorf("smoke_repo_image: primary port: %w", err)
	}

	in := output.SmokeInput{
		Digest:          cmd.Digest,
		ImageRef:        cmd.ImageRef,
		RepoTar:         cmd.RepoTar,
		RepoArchiveURL:  cmd.RepoArchiveURL,
		WorkDir:         wshelpers.PlatformWorkspaceMount,
		Scheduler:       wfEnv,
		ResolvedEnv:     cmd.ResolvedEnv,
		ResolvedSecrets: cmd.ResolvedSecrets,
		Setup:           setup,
		Smoke:           smoke,
		Run:             run,
		Port:            int(primaryPort),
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
	// Masked once, here: every path below either stores this text or returns it,
	// and the raw form must not outlive the call.
	logTail := smokelib.RedactSecrets(res.LogTail, cmd.ResolvedSecrets)

	if res.ExitCode == 0 && res.Failed == "" {
		if perr := u.builds.UpdateSmoke(ctx, cmd.BuildID, repoimagebuild.SmokeUpdate{
			Status:     repoimagebuild.SmokeStatusPassed,
			ExitCode:   0,
			LogTail:    logTail,
			DurationMs: int(res.Duration / time.Millisecond),
			SmokedAt:   now,
		}); perr != nil {
			return Response{}, fmt.Errorf("smoke_repo_image: persist passed: %w", perr)
		}
		return Response{
			Status:   repoimagebuild.SmokeStatusPassed,
			LogTail:  logTail,
			Duration: res.Duration,
		}, nil
	}

	// Tool-class failure: the image ran, the project didn't pass.
	if perr := u.builds.UpdateSmoke(ctx, cmd.BuildID, repoimagebuild.SmokeUpdate{
		Status:     repoimagebuild.SmokeStatusFailed,
		FailedIn:   res.Failed,
		ExitCode:   res.ExitCode,
		LogTail:    logTail,
		DurationMs: int(res.Duration / time.Millisecond),
		SmokedAt:   now,
	}); perr != nil {
		return Response{}, fmt.Errorf("smoke_repo_image: persist failed: %w", perr)
	}
	return Response{
		Status:        repoimagebuild.SmokeStatusFailed,
		FailedIn:      res.Failed,
		ExitCode:      res.ExitCode,
		FailedStep:    res.FailedStep,
		FailedCommand: res.FailedCommand,
		Message:       res.Message,
		LogTail:       logTail,
		Duration:      res.Duration,
	}, fmt.Errorf("%w: %s", ErrSmokeFailed, smokeFailureMessage(res))
}

func smokeFailureMessage(res output.SmokeResult) string {
	if strings.TrimSpace(res.Message) != "" {
		return fmt.Sprintf("%s: %s", res.Failed, strings.TrimSpace(res.Message))
	}
	if res.FailedStep > 0 && res.FailedCommand != "" {
		return fmt.Sprintf("%s: step %d %q exited %d", res.Failed, res.FailedStep, res.FailedCommand, res.ExitCode)
	}
	return fmt.Sprintf("%s exit %d", res.Failed, res.ExitCode)
}

func scriptOrNil(scripts map[string]naokifile.Script, name string) naokifile.Script {
	if s, ok := scripts[name]; ok {
		return s
	}
	return nil
}

func resolveTimeout(env naokifile.Environment) time.Duration {
	d := env.ResolvedTimeout()
	if d > MaxTimeout {
		return MaxTimeout
	}
	return d
}
