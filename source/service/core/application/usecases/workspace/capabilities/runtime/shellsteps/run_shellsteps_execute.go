package shellsteps

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"naokiagents/service/core/application/library/integrationrefs"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/naokifile"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.Pod == nil {
		return Response{}, fmt.Errorf("posix_shell_steps: Environment is required")
	}
	if strings.TrimSpace(cmd.WorkingDir) == "" {
		return Response{}, fmt.Errorf("posix_shell_steps: WorkingDir is required")
	}

	scopes := []map[string]string{cmd.EnvValues, cmd.SecretValues}
	var combined strings.Builder
	var stepIndex atomic.Int32

	resp, err := u.runScript(ctx, cmd, scopes, map[string]string{}, cmd.Script, &combined, &stepIndex)
	if err != nil {
		return resp, err
	}
	if resp.ExitCode != 0 {
		return Response{
			ExitCode:       resp.ExitCode,
			CombinedStdout: combined.String(),
			LastStderr:     resp.LastStderr,
			FailedStep:     resp.FailedStep,
			FailedCommand:  resp.FailedCommand,
		}, nil
	}
	return Response{
		ExitCode:       0,
		CombinedStdout: combined.String(),
	}, nil
}

func (u *UseCase) runScript(
	ctx context.Context,
	cmd Command,
	scopes []map[string]string,
	locals map[string]string,
	script naokifile.Script,
	combined *strings.Builder,
	stepIndex *atomic.Int32,
) (Response, error) {
	for _, a := range script {
		resp, err := u.runAction(ctx, cmd, scopes, locals, a, combined, stepIndex)
		if err != nil || resp.ExitCode != 0 {
			return resp, err
		}
	}
	return Response{}, nil
}

func (u *UseCase) runAction(
	ctx context.Context,
	cmd Command,
	scopes []map[string]string,
	locals map[string]string,
	a naokifile.Action,
	combined *strings.Builder,
	stepIndex *atomic.Int32,
) (Response, error) {
	switch a.Kind {
	case naokifile.ActionRun:
		merged := append([]map[string]string{locals}, scopes...)
		run, _, err := integrationrefs.InterpolateScript(a.Run, merged)
		if err != nil {
			return Response{}, fmt.Errorf("posix_shell_steps: integration reference: %w", err)
		}
		return u.runShell(ctx, cmd, run, combined, int(stepIndex.Add(1)-1))
	case naokifile.ActionSet:
		name, rawVal, ok := naokifile.ParseSetBinding(a.Set)
		if !ok {
			return Response{}, nil
		}
		merged := append([]map[string]string{locals}, scopes...)
		val, _, err := integrationrefs.InterpolateScript(rawVal, merged)
		if err != nil {
			return Response{}, fmt.Errorf("posix_shell_steps: integration reference: %w", err)
		}
		locals[name] = val
		return Response{}, nil
	case naokifile.ActionStep:
		return u.runScript(ctx, cmd, scopes, locals, a.Actions, combined, stepIndex)
	case naokifile.ActionParallel:
		return u.runParallel(ctx, cmd, scopes, locals, a, combined, stepIndex)
	default:
		return Response{}, fmt.Errorf("posix_shell_steps: unknown action kind %q", a.Kind)
	}
}

func (u *UseCase) runParallel(
	ctx context.Context,
	cmd Command,
	scopes []map[string]string,
	locals map[string]string,
	a naokifile.Action,
	combined *strings.Builder,
	stepIndex *atomic.Int32,
) (Response, error) {
	parCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		errs    []error
		fail    Response
		hasFail bool
	)

	for _, child := range a.Actions {
		wg.Add(1)
		go func(child naokifile.Action) {
			defer wg.Done()
			if parCtx.Err() != nil {
				return
			}
			childLocals := map[string]string{}
			for k, v := range locals {
				childLocals[k] = v
			}
			var localOut strings.Builder
			resp, err := u.runAction(parCtx, cmd, scopes, childLocals, child, &localOut, stepIndex)
			mu.Lock()
			defer mu.Unlock()
			combined.WriteString(localOut.String())
			if err != nil {
				errs = append(errs, err)
				cancel()
				return
			}
			if resp.ExitCode != 0 && !hasFail {
				hasFail = true
				fail = resp
				cancel()
			}
		}(child)
	}
	wg.Wait()

	if len(errs) > 0 {
		return Response{
				CombinedStdout: combined.String(),
				LastStderr:     fail.LastStderr,
				FailedStep:     fail.FailedStep,
				FailedCommand:  fail.FailedCommand,
			},
			fmt.Errorf("posix_shell_steps: parallel %q: %w", a.Label, errors.Join(errs...))
	}
	if hasFail {
		return fail, nil
	}
	return Response{}, nil
}

func (u *UseCase) runShell(
	ctx context.Context,
	cmd Command,
	run string,
	combined *strings.Builder,
	idx int,
) (Response, error) {
	ex, execErr := cmd.Pod.Exec(ctx, []string{"/bin/sh", "-c", run}, cmd.WorkingDir)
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
			"step_index", idx,
			"exit_code", ex.ExitCode,
			"output", truncate(sanitized, 4096),
		)))
	}
	if execErr != nil {
		return Response{
			CombinedStdout: combined.String(),
			LastStderr:     ex.Stderr,
			FailedStep:     idx + 1,
			FailedCommand:  truncateCommand(run),
		}, fmt.Errorf("posix_shell_steps: step %d: %w", idx+1, execErr)
	}
	if ex.ExitCode != 0 {
		return Response{
			ExitCode:       ex.ExitCode,
			CombinedStdout: combined.String(),
			LastStderr:     ex.Stderr,
			FailedStep:     idx + 1,
			FailedCommand:  truncateCommand(run),
		}, nil
	}
	return Response{}, nil
}

func truncateCommand(command string) string {
	const maxRunes = 300
	runes := []rune(command)
	if len(runes) <= maxRunes {
		return command
	}
	return string(runes[:maxRunes-1]) + "…"
}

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
