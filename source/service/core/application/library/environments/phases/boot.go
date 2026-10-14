package phases

import (
	"context"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	environments "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/services/ecosystem"
)

// Booted is one service's unit, once it is up and ready to be set up.
//
// Pod is an executor and not a driver handle: everything downstream of a boot —
// clearing the workspace, cloning, SETUP, the supervisor, readiness — runs one
// command at a time inside one unit. Nothing here provisions or tears anything
// down, so nothing here needs to be able to.
type Booted struct {
	Key string
	Pod unit.Executor

	// WorkingDir is the effective workspace directory inside the container.
	WorkingDir string
}

// PrepareSpec injects the group-scoped NKI wiring into a unit spec, and is what
// is left of BootService now that the caller provisions every unit in one call.
//
// It used to boot one container at a time, which is how the old port worked: make
// a live group, add units to it, roll the group back if any of them failed. The
// contract provisions the whole set or none of it, so booting moved to the caller
// and what remains is the part every consumer needed anyway — resolving nki
// references and injecting NKI__SERVICE__* / NKI__TARGET before the unit starts,
// so the app reads its wiring from env instead of sniffing the Host.
//
// It mutates spec.Env in place, which is what the caller wants: the spec it is
// about to hand to Provision.
func PrepareSpec(spec *ecosystem.Unit, nki *environments.NkiResolver) error {
	if spec == nil {
		return fmt.Errorf("phases: nil unit spec")
	}
	if strings.TrimSpace(spec.Name) == "" {
		return fmt.Errorf("phases: empty service key")
	}
	if spec.Env == nil {
		spec.Env = map[string]string{}
	}
	environments.ApplyNkiEnv(spec.Env, nki)
	return nil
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
		Pod:          booted.Pod,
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
	res, err := booted.Pod.Exec(ctx, []string{"/bin/sh", "-c", environments.SupervisorInstallCommand(script)}, booted.WorkingDir)
	if err != nil {
		return fmt.Errorf("start supervisor: %w", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("start supervisor exit %d: %s", res.ExitCode, res.Stderr)
	}
	return nil
}

// RestartSupervisor updates RUN in-place when the supervisor exists, otherwise
// installs it. The latter is required when the initial boot failed in SETUP/BUILD.
func RestartSupervisor(ctx context.Context, booted Booted, run naokifile.Script) error {
	check, err := booted.Pod.Exec(ctx, []string{"/bin/sh", "-c", `pid=$(cat /tmp/naoki-supervisor.pid 2>/dev/null || true); [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null`}, "/")
	if err != nil {
		return fmt.Errorf("check supervisor: %w", err)
	}
	if check.ExitCode != 0 {
		return StartSupervisor(ctx, booted, run)
	}
	body := environments.RunScriptBody(run)
	// The supervisor stops RUN with `pkill -f '/tmp/naoki-run.sh'`, which matches any
	// command line holding that path — this one included. Spelling the path through a
	// variable keeps the restart from killing itself (it used to end in exit -1).
	command := fmt.Sprintf(`old_pid=$(cat /tmp/naoki-run.pid 2>/dev/null || true)
: > /tmp/naoki-run.log
run_dir=/tmp
cat > "$run_dir/naoki-run.sh" <<'NAOKI_RUN'
%s
NAOKI_RUN
touch /tmp/naoki-run.restart
attempt=0
while [ -f /tmp/naoki-run.restart ] || [ "$(cat /tmp/naoki-run.pid 2>/dev/null || true)" = "$old_pid" ]; do
  attempt=$((attempt + 1))
  [ "$attempt" -lt 10 ] || exit 1
  sleep 1
done
`, body)
	res, err := booted.Pod.Exec(ctx, []string{"/bin/sh", "-c", command}, booted.WorkingDir)
	if err != nil {
		return fmt.Errorf("restart supervisor: %w", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("restart supervisor exit %d: %s%s", res.ExitCode, strings.TrimSpace(res.Stderr), environments.RunLogTail(ctx, booted.Pod))
	}
	return nil
}

// PublishedPortsFrom reads the host side of each container port out of what
// Provision already reported.
//
// This used to call Operator.ReachableAddr once per ephemeral port and parse the
// host:port string it answered. The contract resolves the address when it
// provisions and hands it back in ProvisionedUnit.Address, so the round trips are
// gone — and with them the only place in this package that addressed a unit by
// deriving a coordinate instead of using the one it was given.
//
// A driver that does not declare CapPublishedPorts reports published equal to
// declared, which is the truth for a driver that republishes nothing.
func PublishedPortsFrom(addr ecosystem.Address, specs []naokifile.PortSpec) ([]environments.PublishedPort, error) {
	published := make(map[uint16]uint16, len(addr.Ports))
	for _, b := range addr.Ports {
		published[b.UnitPort] = b.PublishedPort
	}

	out := make([]environments.PublishedPort, 0, len(specs))
	for _, spec := range specs {
		containerPort := spec.ContainerPort
		if containerPort == 0 {
			continue
		}
		hostPort := spec.HostPort
		if hostPort == 0 {
			got, ok := published[containerPort]
			if !ok || got == 0 {
				return nil, fmt.Errorf("resolve published port %d: the driver reported no binding for it", containerPort)
			}
			hostPort = got
		}
		out = append(out, environments.PublishedPort{
			HostPort:      int(hostPort),
			ContainerPort: int(containerPort),
		})
	}
	return out, nil
}

// WaitReady blocks until the group's entry service reports ready or timeout elapses.
func WaitReady(ctx context.Context, booted Booted, entry Entry, timeout time.Duration) error {
	return environments.WaitEnvironmentReady(ctx, booted.Pod, entry.Port, entry.HealthPath, timeout)
}
