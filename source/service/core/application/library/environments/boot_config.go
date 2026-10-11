package environments

import (
	"context"
	"fmt"
	"strings"
	"time"

	agentlooptools "naokiagents/service/core/application/library/tools"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
)

// BootConfig builds EnvironmentConfig for an environment workload.
// IMAGE.PORTS drives published port bindings (compose-style host:container).
func BootConfig(environmentID string, ws proclib.WorkspaceEnv, serviceKey string, peerEnv map[string]string) (output.EnvironmentConfig, error) {
	portSpecs, err := ws.Naoki.Image.ResolvedPorts()
	if err != nil {
		return output.EnvironmentConfig{}, fmt.Errorf("ports: %w", err)
	}
	primaryPort, err := ws.Naoki.Image.PrimaryPort()
	if err != nil {
		return output.EnvironmentConfig{}, err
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

	// Prefer the evaluated OCI image digest; fall back to the NAOKIFILE base image
	// for zero-config development boots that never baked an image (ws.Build == nil).
	image := strings.TrimSpace(ws.Naoki.Image.Base)
	if ws.Build != nil && strings.TrimSpace(ws.Build.Digest) != "" {
		image = ws.Build.Digest
	}
	if image == "" {
		return output.EnvironmentConfig{}, fmt.Errorf("boot config: no image digest and no IMAGE.BASE for %s/%s", ws.Owner, ws.Name)
	}

	rtLim := ws.Naoki.MergedWorkflowsEnvironment().ResolvedLimits()
	cfg := output.EnvironmentConfig{
		Image: image,
		Command: []string{"/bin/sh", "-c", keepAliveUntilSupervisor()},
		Mounts: []output.Mount{{
			Path:      agentlooptools.WorkspacePath,
			Ephemeral: true,
		}},
		WorkingDir: agentlooptools.WorkspacePath,
		Env:        env,
		Resources: output.ResourceLimits{
			CPUCores:    rtLim.CPUCores,
			MemoryBytes: rtLim.MemoryBytes,
		},
		NetworkMode: output.NetworkBridge,
		JobID:       environmentID,
		Ports:       portSpecsToBindings(portSpecs),
		Labels: map[string]string{
			"naoki.environment_id": environmentID,
			"naoki.job_id":     environmentID,
			"naoki.phase":      "environment",
			"naoki.repo_key":   ws.Owner + "/" + ws.Name,
			"naoki.service":    serviceKey,
		},
	}
	return cfg, nil
}

// EffectiveWorkspaceDir returns cfg.WorkingDir when set, otherwise the default
// platform workspace mount (/workspace).
func EffectiveWorkspaceDir(cfg output.EnvironmentConfig) string {
	if wd := strings.TrimSpace(cfg.WorkingDir); wd != "" {
		return wd
	}
	return agentlooptools.WorkspacePath
}

func portSpecsToBindings(specs []naokifile.PortSpec) []output.PortMapping {
	out := make([]output.PortMapping, 0, len(specs))
	for _, s := range specs {
		out = append(out, output.PortMapping{
			HostPort:        s.HostPort,
			EnvironmentPort: s.ContainerPort,
			Protocol:        s.Protocol,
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
	runBody := flattenScript(run)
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
  /bin/sh /tmp/naoki-run.sh >>/tmp/naoki-run.log 2>&1 &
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
func WaitEnvironmentReady(ctx context.Context, env output.Environment, port int, healthPath string, timeout time.Duration) error {
	if healthPath == "" {
		healthPath = "/"
	}
	deadline := time.Now().Add(timeout)
	statusProbe := "test -f /tmp/naoki-run.status && grep -qx running /tmp/naoki-run.status"
	portProbe := fmt.Sprintf(
		`node -e "const h=require('http');h.get('http://127.0.0.1:%d%q',r=>{process.exit(r.statusCode===200?0:1)}).on('error',()=>process.exit(1))"`,
		port, healthPath,
	)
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
