package phases

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	environments "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

// Booted is one service's container after BootService.
type Booted struct {
	Key string
	Env output.Environment

	// WorkingDir is the effective workspace directory inside the container.
	WorkingDir string
}

// BootService starts one service's container in group.
//
// The caller supplies the fully-formed EnvironmentConfig — image, mounts, ports and
// labels differ per consumer (the platform mounts ephemeral storage and boots a
// registry digest; the devtool bind-mounts the developer's working tree). What
// BootService guarantees for everyone is that the group-scoped NKI__* wiring is
// injected into the config env before the container starts, and that the effective
// working directory is derived the same way afterwards.
func BootService(ctx context.Context, group output.EnvironmentsGroup, key string, config output.EnvironmentConfig, nki *environments.NkiResolver) (Booted, error) {
	if group == nil {
		return Booted{}, fmt.Errorf("phases: nil environments group")
	}
	if strings.TrimSpace(key) == "" {
		return Booted{}, fmt.Errorf("phases: empty service key")
	}
	// Resolve nki references (sugar or canonical) already present in the values and
	// inject the group-scoped NKI__SERVICE__* / NKI__TARGET vars, so the app reads
	// its wiring from env instead of sniffing Host.
	environments.ApplyNkiEnv(config.Env, nki)

	env, err := group.Boot(ctx, key, config)
	if err != nil {
		return Booted{}, fmt.Errorf("boot container: %w", err)
	}
	return Booted{
		Key:        key,
		Env:        env,
		WorkingDir: environments.EffectiveWorkspaceDir(env.Config()),
	}, nil
}

// ScriptValues are the variable scopes a script resolves against. SecretValues are
// redacted from logged output by the shell-steps runner.
type ScriptValues struct {
	EnvValues    map[string]string
	SecretValues map[string]string
}

// ErrScriptNotFound reports that the NAOKIFILE declares no script by that name.
// Callers decide whether that is fatal: SETUP is optional at boot, an explicitly
// requested `nkfile exec <NAME>` is not.
type ErrScriptNotFound struct{ Name string }

func (e ErrScriptNotFound) Error() string {
	return fmt.Sprintf("WORKFLOWS.SCRIPTS.%s not found", e.Name)
}

// RunNamedScript runs WORKFLOWS.SCRIPTS.<name> from n inside booted.
//
// It applies the NAOKIFILE's resolved workflow timeout, and returns the script's
// exit code separately from err: a non-zero exit is a script failure, not an
// infrastructure failure. Returns ErrScriptNotFound when n declares no such script.
//
// The script is assumed already validated. naokifile.Validate walks every entry in
// WORKFLOWS.SCRIPTS, so callers that validated the NAOKIFILE have nothing more to do;
// callers that did not are choosing to run unvalidated actions, and re-checking here
// would only move that failure to a less useful place.
func RunNamedScript(
	ctx context.Context,
	runner interfaces.WorkspaceShellStepsService,
	booted Booted,
	n naokifile.Naokifile,
	name string,
	values ScriptValues,
) (exitCode int, lastStderr string, err error) {
	if runner == nil {
		return 0, "", fmt.Errorf("phases: nil shell steps runner")
	}
	script, ok := n.Workflows.Scripts[name]
	if !ok {
		return 0, "", ErrScriptNotFound{Name: name}
	}
	timeout := n.MergedWorkflowsEnvironment().ResolvedTimeout()
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	res, err := runner.Execute(runCtx, interfaces.WorkspaceShellStepsRequest{
		Environment:  booted.Env,
		WorkingDir:   booted.WorkingDir,
		Script:       script,
		EnvValues:    values.EnvValues,
		SecretValues: values.SecretValues,
	})
	if err != nil {
		return 0, res.LastStderr, fmt.Errorf("%s: %w", strings.ToLower(name), err)
	}
	return res.ExitCode, res.LastStderr, nil
}

// StartSupervisor installs and starts the RUN supervisor inside booted, which keeps
// the long-running process alive and supports soft reboot. Platform-only today: the
// nkfile contract stops after SETUP and never starts RUN/SERVE.
func StartSupervisor(ctx context.Context, booted Booted, run naokifile.Script) error {
	script := environments.RunSupervisorScript(run)
	res, err := booted.Env.Exec(ctx, []string{"/bin/sh", "-c", environments.SupervisorInstallCommand(script)}, booted.WorkingDir)
	if err != nil {
		return fmt.Errorf("start supervisor: %w", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("start supervisor exit %d: %s", res.ExitCode, res.Stderr)
	}
	return nil
}

// PublishedPorts resolves the host side of each container port in specs.
//
// A spec with a fixed HostPort is reported as-is. A spec with HostPort 0 was
// published ephemerally, so the actual assigned port is read back from the provider
// via ContainerReachableAddr.
func PublishedPorts(
	ctx context.Context,
	provider output.EnvironmentsProvider,
	booted Booted,
	groupID string,
	specs []naokifile.PortSpec,
) ([]environments.PublishedPort, error) {
	out := make([]environments.PublishedPort, 0, len(specs))
	for _, spec := range specs {
		containerPort := int(spec.ContainerPort)
		if containerPort <= 0 {
			continue
		}
		hostPort := int(spec.HostPort)
		if hostPort <= 0 {
			addr, err := provider.ContainerReachableAddr(ctx, booted.Env.Name(), groupID, containerPort)
			if err != nil {
				return nil, fmt.Errorf("resolve published port %d: %w", containerPort, err)
			}
			_, portStr, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, fmt.Errorf("parse published addr %q: %w", addr, err)
			}
			hostPort, err = strconv.Atoi(portStr)
			if err != nil || hostPort <= 0 {
				return nil, fmt.Errorf("invalid published host port in %q", addr)
			}
		}
		out = append(out, environments.PublishedPort{
			HostPort:      hostPort,
			ContainerPort: containerPort,
		})
	}
	return out, nil
}

// WaitReady blocks until the group's entry service reports ready or timeout elapses.
func WaitReady(ctx context.Context, booted Booted, entry Entry, timeout time.Duration) error {
	return environments.WaitEnvironmentReady(ctx, booted.Env, entry.Port, entry.HealthPath, timeout)
}
