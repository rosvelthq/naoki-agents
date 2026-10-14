package environments

import (
	"context"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/library/integrationrefs"
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/unit"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/services/ecosystem"
)

// BootConfig builds pod.Spec for a preview/environment workload.
// portSpecs are platform publish bindings (HostPort 0 → Docker assigns);
// IMAGE.PORTS only supplies the container listen side.
// BootConfig builds one unit's spec for a preview environment.
//
// It returns a unit and no longer an ecosystem-scoped spec, because the contract
// provisions every unit in one call: the ecosystem's own fields — its name and the
// labels every unit shares — belong to the caller that owns the whole set.
//
// Two fields here are honoured only by a driver that declares the matching
// capability, and the caller gates them because only the caller knows the driver:
// Command (the keep-alive that waits for the supervisor) and Labels. See
// unitSpecFor in the boot use case.
func BootConfig(environmentID string, ws proclib.Workspace, serviceKey string, peerEnv map[string]string, portSpecs []naokifile.PortSpec) (ecosystem.Unit, error) {
	if len(portSpecs) == 0 {
		var err error
		portSpecs, err = ws.Naoki.Image.ResolvedPorts()
		if err != nil {
			return ecosystem.Unit{}, fmt.Errorf("ports: %w", err)
		}
	}
	primaryPort, err := ws.Naoki.Image.PrimaryPort()
	if err != nil {
		return ecosystem.Unit{}, err
	}
	if primaryPort <= 0 {
		primaryPort = environment.DefaultPort
	}

	env := proclib.MergedRuntimeEnv(ws)
	env["PORT"] = fmt.Sprintf("%d", primaryPort)
	env["NAOKI_WORKDIR"] = agentlooptools.WorkspacePath
	for k, v := range peerEnv {
		env[k] = v
	}

	cfg := ecosystem.Unit{
		Name:       serviceKey,
		Image:      ws.Build.Digest,
		Command:    []string{"/bin/sh", "-c", keepAliveUntilSupervisor()},
		WorkingDir: agentlooptools.WorkspacePath,
		Env:        env,
		Mounts: []ecosystem.Mount{{
			Path:      agentlooptools.WorkspacePath,
			Ephemeral: true,
		}},
		Ports:  portSpecsToBindings(portSpecs),
		Limits: LimitsFromNaokifile(ws.Naoki.MergedWorkflowsEnvironment()),
		Net:    ecosystem.NetBridge,
		// Per-unit only. The ecosystem-wide ones (environment_id, job_id, phase)
		// are the caller's, because they are the same for every unit and they are
		// what the reaper and teardown actually select on.
		Labels: map[string]string{
			"naoki.repo_key": ws.Owner + "/" + ws.Name,
			"naoki.service":  serviceKey,
		},
	}
	return cfg, nil
}

// EnvironmentLabels are the labels every unit of a preview environment shares.
// These are the ones that are selected on: the reaper lists by naoki.phase and
// teardown lists by naoki.environment_id.
func EnvironmentLabels(environmentID string) map[string]string {
	return map[string]string{
		"naoki.environment_id": environmentID,
		"naoki.job_id":         environmentID,
		"naoki.phase":          "environment",
	}
}

// EffectiveWorkspaceDir returns cfg.WorkingDir when set, otherwise the default
// platform workspace mount (/workspace).
func EffectiveWorkspaceDir(cfg ecosystem.Unit) string {
	if wd := strings.TrimSpace(cfg.WorkingDir); wd != "" {
		return wd
	}
	return agentlooptools.WorkspacePath
}

func portSpecsToBindings(specs []naokifile.PortSpec) []ecosystem.Port {
	specs = naokifile.UniquePublishPorts(specs)
	out := make([]ecosystem.Port, 0, len(specs))
	for _, s := range specs {
		out = append(out, ecosystem.Port{
			Port:          s.ContainerPort,
			PublishedPort: s.HostPort,
			Protocol:      s.Protocol,
		})
	}
	return out
}

func keepAliveUntilSupervisor() string {
	return "while [ ! -f /tmp/naoki-supervisor.pid ]; do sleep 1; done; " +
		"while kill -0 $(cat /tmp/naoki-supervisor.pid) 2>/dev/null; do sleep 2; done"
}

// RunSupervisorScript returns a shell script that supervises RUN with soft-reboot support.
func RunSupervisorScript(run naokifile.Script) string {
	runBody := RunScriptBody(run)
	return strings.TrimSpace(fmt.Sprintf(`#!/bin/sh
set -eu
STATUS=/tmp/naoki-run.status
RESTART=/tmp/naoki-run.restart
rm -f "$RESTART"
write_status() { echo "$1" > "$STATUS"; }
# RUN starts in its own session (setsid), so its pid is its process group: killing the
# group takes the dev server with it. Killing only the sh wrapper left the old server
# on the port, and a broken restart looked ready.
kill_run() {
  pid=$(cat /tmp/naoki-run.pid 2>/dev/null || true)
  if [ -n "$pid" ]; then
    kill -TERM -"$pid" 2>/dev/null || true
    i=0
    while kill -0 -"$pid" 2>/dev/null && [ "$i" -lt 10 ]; do i=$((i + 1)); sleep 0.5; done
    kill -KILL -"$pid" 2>/dev/null || true
  fi
  pkill -f '/tmp/naoki-run.sh' 2>/dev/null || true
  wait 2>/dev/null || true
}
start_run() {
  kill_run
  write_status running
  # New session so ECS/Docker Exec teardown does not SIGHUP RUN (same idea as procmanager).
  setsid /bin/sh /tmp/naoki-run.sh >>/tmp/naoki-run.log 2>&1 </dev/null &
  echo $! > /tmp/naoki-run.pid
}
cat > /tmp/naoki-run.sh <<'NAOKI_RUN'
%s
NAOKI_RUN
start_run
while true; do
  if [ -f "$RESTART" ]; then rm -f "$RESTART"; start_run; fi
  pid=$(cat /tmp/naoki-run.pid 2>/dev/null || true)
  if [ -n "$pid" ] && ! kill -0 "$pid" 2>/dev/null; then write_status crashed; fi
  sleep 2
done
`, runBody))
}

// RunScriptBody resolves the RUN script exactly as the supervisor does so an
// in-place retry can update /tmp/naoki-run.sh before signaling the supervisor.
func RunScriptBody(run naokifile.Script) string {
	// nki.<path> sugar → canonical NKI__ names; the container shell resolves them from
	// the injected NKI__SERVICE__* / NKI__TARGET env at runtime.
	runBody, err := integrationrefs.Flatten(flattenScript(run))
	if err != nil {
		// Validation rejects malformed references before boot. Keep the source
		// visible if this helper is called independently with invalid input.
		runBody = flattenScript(run)
	}
	runBody = FlattenNkiSugar(runBody)
	return strings.TrimSpace(runBody)
}

// SupervisorInstallCommand writes the supervisor script and starts it in the background.
func SupervisorInstallCommand(supervisorScript string) string {
	return fmt.Sprintf(
		"cat > /tmp/naoki-supervisor.sh <<'NAOKI_SUPERVISOR'\n%s\nNAOKI_SUPERVISOR\nnohup /bin/sh /tmp/naoki-supervisor.sh >/tmp/naoki-supervisor.log 2>&1 & echo $! > /tmp/naoki-supervisor.pid\n",
		supervisorScript,
	)
}

var (
	readinessProbeInterval = 2 * time.Second
	readinessLoopbackGrace = 20 * time.Second
)

// WaitEnvironmentReady blocks until RUN listens on the primary port on a
// wildcard address.
func WaitEnvironmentReady(ctx context.Context, env unit.Executor, port int, healthPath string, timeout time.Duration) error {
	_ = healthPath
	deadline := time.Now().Add(timeout)
	var loopbackSince time.Time
	for time.Now().Before(deadline) {
		stateRes, err := env.Exec(ctx, []string{"/bin/sh", "-c", ListeningState(port)}, "/")
		if err == nil && strings.TrimSpace(stateRes.Stdout) == "wildcard" {
			return nil
		}
		state := strings.TrimSpace(stateRes.Stdout)

		statusRes, statusErr := env.Exec(ctx, []string{"/bin/sh", "-c", readRunStatusScript()}, "/")
		if statusErr == nil && strings.TrimSpace(statusRes.Stdout) == "crashed" {
			return fmt.Errorf("the app (RUN) exited before listening on port %d%s", port, readinessLogSuffix(ctx, env))
		}

		now := time.Now()
		if state == "loopback" {
			if loopbackSince.IsZero() {
				loopbackSince = now
			}
			if now.Sub(loopbackSince) >= readinessLoopbackGrace {
				return fmt.Errorf(
					"the app listens on 127.0.0.1:%d only; bind it to 0.0.0.0 (for example --host 0.0.0.0)%s",
					port, readinessLogSuffix(ctx, env),
				)
			}
		} else {
			loopbackSince = time.Time{}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(readinessProbeInterval):
		}
	}
	portsRes, _ := env.Exec(ctx, []string{"/bin/sh", "-c", ListeningPorts()}, "/")
	ports := strings.TrimSpace(portsRes.Stdout)
	if ports == "" {
		ports = "none"
	}
	return fmt.Errorf("nothing listened on port %d after %s; listening ports: %s%s", port, timeout, ports, readinessLogSuffix(ctx, env))
}

func readRunStatusScript() string {
	return `status=
if [ -r /tmp/naoki-run.status ]; then IFS= read -r status < /tmp/naoki-run.status || true; fi
printf '%s\n' "$status"`
}

// RunLogTail is ": <last lines of RUN's log>", or "" when there is none. It turns an
// error that would only carry an exit code into one that says why the app stopped.
func RunLogTail(ctx context.Context, env unit.Executor) string {
	return readinessLogSuffix(ctx, env)
}

func readinessLogSuffix(ctx context.Context, env unit.Executor) string {
	res, err := env.Exec(ctx, []string{"/bin/sh", "-c", lastLinesScript("/tmp/naoki-run.log", 30)}, "/")
	if err != nil {
		return ""
	}
	detail := strings.TrimSpace(res.Stdout + res.Stderr)
	if detail == "" {
		return ""
	}
	return ": " + detail
}

func lastLinesScript(path string, count int) string {
	return fmt.Sprintf(`file=%s
[ -r "$file" ] || exit 0
last_lines=
line_count=0
newline='
'
while IFS= read -r line || [ -n "$line" ]; do
  if [ -z "$last_lines" ]; then last_lines=$line; else last_lines="$last_lines$newline$line"; fi
  line_count=$((line_count + 1))
  if [ "$line_count" -gt %d ]; then
    last_lines=${last_lines#*"$newline"}
    line_count=$((line_count - 1))
  fi
done < "$file"
printf '%%s\n' "$last_lines"`, shellQuote(path), count)
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func flattenScript(script naokifile.Script) string {
	var b strings.Builder
	for _, a := range script {
		if a.Kind != naokifile.ActionRun {
			continue
		}
		run := strings.TrimSpace(a.Run)
		if run == "" {
			continue
		}
		fmt.Fprintf(&b, "%s\n", run)
	}
	return b.String()
}
