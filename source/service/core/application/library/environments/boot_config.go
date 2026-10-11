package environments

import (
	"context"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/library/integrationrefs"
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/services/agentruntime/tools/unit"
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
	// nki.<path> sugar → canonical NKI__ names; the container shell resolves them from
	// the injected NKI__SERVICE__* / NKI__TARGET env at runtime.
	runBody, err := integrationrefs.Flatten(flattenScript(run))
	if err != nil {
		// Validation rejects malformed references before boot. Keep the source
		// visible if this helper is called independently with invalid input.
		runBody = flattenScript(run)
	}
	runBody = FlattenNkiSugar(runBody)
	return strings.TrimSpace(fmt.Sprintf(`#!/bin/sh
set -eu
STATUS=/tmp/naoki-run.status
RESTART=/tmp/naoki-run.restart
rm -f "$RESTART"
write_status() { echo "$1" > "$STATUS"; }
kill_run() { pkill -f '/tmp/naoki-run.sh' 2>/dev/null || true; wait 2>/dev/null || true; }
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

// SupervisorInstallCommand writes the supervisor script and starts it in the background.
func SupervisorInstallCommand(supervisorScript string) string {
	return fmt.Sprintf(
		"cat > /tmp/naoki-supervisor.sh <<'NAOKI_SUPERVISOR'\n%s\nNAOKI_SUPERVISOR\nnohup /bin/sh /tmp/naoki-supervisor.sh >/tmp/naoki-supervisor.log 2>&1 & echo $! > /tmp/naoki-supervisor.pid\n",
		supervisorScript,
	)
}

// WaitEnvironmentReady blocks until the supervisor reports running or the HTTP health probe succeeds.
func WaitEnvironmentReady(ctx context.Context, env unit.Executor, port int, healthPath string, timeout time.Duration) error {
	if healthPath == "" {
		healthPath = "/"
	}
	deadline := time.Now().Add(timeout)
	statusProbe := "test -f /tmp/naoki-run.status && grep -qx running /tmp/naoki-run.status"
	portProbe := agnosticHTTPProbe(port, healthPath)
	for time.Now().Before(deadline) {
		for _, probe := range []string{statusProbe, portProbe} {
			res, err := env.Exec(ctx, []string{"/bin/sh", "-c", probe}, "/")
			if err == nil && res.ExitCode == 0 {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	logRes, _ := env.Exec(ctx, []string{"/bin/sh", "-c", "tail -30 /tmp/naoki-run.log 2>/dev/null; tail -10 /tmp/naoki-supervisor.log 2>/dev/null"}, "/")
	detail := strings.TrimSpace(logRes.Stdout + logRes.Stderr)
	if detail == "" {
		return fmt.Errorf("readiness timeout for container port %d", port)
	}
	return fmt.Errorf("readiness timeout for container port %d: %s", port, detail)
}

// agnosticHTTPProbe builds a stack-agnostic HTTP readiness check. It prefers curl,
// then wget, then node — whichever the image ships — and exits non-zero when none
// is present so readiness falls back to the supervisor status file. Nothing here
// requires a Node base image; the check confirms a 2xx/3xx on the health path.
func agnosticHTTPProbe(port int, healthPath string) string {
	url := fmt.Sprintf("http://127.0.0.1:%d%s", port, healthPath)
	nodeCheck := fmt.Sprintf(
		`node -e "require('http').get('%s',r=>process.exit(r.statusCode>=200&&r.statusCode<400?0:1)).on('error',()=>process.exit(1))"`,
		url,
	)
	return strings.Join([]string{
		"if command -v curl >/dev/null 2>&1; then curl -fsS -o /dev/null --max-time 2 '" + url + "';",
		"elif command -v wget >/dev/null 2>&1; then wget -q -T 2 -O /dev/null '" + url + "';",
		"elif command -v node >/dev/null 2>&1; then " + nodeCheck + ";",
		"else exit 1; fi",
	}, " ")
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
