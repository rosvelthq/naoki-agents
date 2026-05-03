package posix_shell_steps

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

// UseCase runs sequential POSIX shell steps via [output.ContainerRuntime.Exec] (/bin/sh -c …).
type UseCase struct {
	rt output.ContainerRuntime
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase binds to rt.
func NewUseCase(rt output.ContainerRuntime) *UseCase {
	return &UseCase{rt: rt}
}

// Execute runs Steps. Tool failure: nonzero ExitCode, nil error. Infra failure: (_, err).
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if u == nil || u.rt == nil {
		return Response{}, fmt.Errorf("posix_shell_steps: nil runtime")
	}
	if strings.TrimSpace(cmd.ContainerID) == "" {
		return Response{}, fmt.Errorf("posix_shell_steps: ContainerID is required")
	}
	if strings.TrimSpace(cmd.WorkingDir) == "" {
		return Response{}, fmt.Errorf("posix_shell_steps: WorkingDir is required")
	}

	var combined strings.Builder
	for i := range cmd.Steps {
		step := cmd.Steps[i]
		ex, execErr := u.rt.Exec(ctx, cmd.ContainerID, []string{"/bin/sh", "-c", step.Run}, cmd.WorkingDir)
		combined.WriteString(ex.Stdout)
		if cmd.Emit != nil {
			cmd.Emit(ex.Stdout, ex.Stderr)
		}
		if cmd.Logger != nil {
			raw := ex.Stdout
			if ex.Stderr != "" {
				raw += ex.Stderr
			}
			sanitized := redact(cmd.EnvValues, redact(cmd.SecretValues, raw))
			cmd.Logger.Log(domainlog.NewDebug("step_output", domainlog.Fields(
				"step_index", i,
				"exit_code", ex.ExitCode,
				"output", truncate(sanitized, 4096),
			)))
		}
		if execErr != nil {
			return Response{
				CombinedStdout: combined.String(),
				LastStderr:     ex.Stderr,
			}, fmt.Errorf("posix_shell_steps: step %d: %w", i+1, execErr)
		}
		if ex.ExitCode != 0 {
			return Response{
				ExitCode:       ex.ExitCode,
				CombinedStdout: combined.String(),
				LastStderr:     ex.Stderr,
			}, nil
		}
	}
	return Response{
		ExitCode:       0,
		CombinedStdout: combined.String(),
	}, nil
}

// redact replaces every value in values with "[redacted]" in s.
// Called once with SecretValues and once with EnvValues.
func redact(values map[string]string, s string) string {
	if len(values) == 0 || s == "" {
		return s
	}
	for _, v := range values {
		if v == "" {
			continue
		}
		s = strings.ReplaceAll(s, v, "[redacted]")
	}
	return s
}

func truncate(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "…"
}
