package bootstrap

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	wshelpers "naokiagents/service/core/application/usecases/workspace/helpers"
	"naokiagents/service/core/ports/output"
)

// UseCase boots a POSIX workspace environment via [output.EnvironmentsProvider].
type UseCase struct {
	provider output.EnvironmentsProvider
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase wires the bootstrap orchestrator backed by provider.
func NewUseCase(provider output.EnvironmentsProvider) *UseCase {
	return &UseCase{provider: provider}
}

// Execute creates and starts the workspace environment.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if u == nil || u.provider == nil {
		return Response{}, fmt.Errorf("bootstrap: nil environments provider")
	}
	mount := wshelpers.EffectiveWorkspaceMount(cmd.WorkspaceMount)

	img := strings.TrimSpace(cmd.Image)
	if img == "" {
		return Response{}, fmt.Errorf("bootstrap: image is required")
	}

	env := wshelpers.MergeGitTerminalPrompt(cmd.Env)
	labels := make(map[string]string, len(cmd.Labels))
	for k, v := range cmd.Labels {
		labels[k] = v
	}

	wsMount, err := u.resolveMount(cmd, mount)
	if err != nil {
		return Response{}, err
	}

	group := u.provider.NewGroup()

	wsEnv, err := group.Boot(ctx, "workspace", output.EnvironmentConfig{
		Image:       img,
		Command:     keepAliveShellCmd(),
		Mounts:      []output.Mount{wsMount},
		Env:         env,
		Resources:   cmd.ResourceLimits,
		NetworkMode: cmd.NetworkMode,
		JobID:       strings.TrimSpace(cmd.JobID),
		Labels:      labels,
		WorkingDir:  mount,
	})
	if err != nil {
		_ = group.Disconnect()
		if !wsMount.Ephemeral && strings.Contains(strings.ToLower(err.Error()), "bind source path does not exist") {
			return Response{}, fmt.Errorf("%w (host mount source was %s — "+
				"on Docker Desktop ensure Settings → Resources → File sharing covers this subtree; "+
				"avoid iCloud-/network-backed directories for bind mounts)", err, wsMount.HostPath)
		}
		return Response{}, err
	}

	grace := cmd.StopTimeout
	if grace <= 0 {
		grace = 5 * time.Second
	}

	return Response{Session: &Session{
		group:          group,
		env:            wsEnv,
		execWorkingDir: mount,
		stopGrace:      grace,
	}}, nil
}

// resolveMount builds the workspace Mount for cfg. An empty
// HostWorkspaceHostPath produces an ephemeral (environment-managed) mount;
// a non-empty path produces a host bind mount after basic validation.
func (u *UseCase) resolveMount(cmd Command, mountPath string) (output.Mount, error) {
	hostRaw := filepath.Clean(strings.TrimSpace(cmd.HostWorkspaceHostPath))
	if hostRaw == "" || hostRaw == "." {
		return output.Mount{
			Path:      mountPath,
			ReadOnly:  cmd.ReadOnly,
			Ephemeral: true,
		}, nil
	}

	hostAbs, err := filepath.Abs(hostRaw)
	if err != nil {
		return output.Mount{}, fmt.Errorf("bootstrap: abs workspace %q: %w", hostRaw, err)
	}
	fi, err := os.Stat(hostAbs)
	if err != nil {
		return output.Mount{}, fmt.Errorf("bootstrap: stat workspace %q: %w", hostAbs, err)
	}
	if !fi.IsDir() {
		return output.Mount{}, fmt.Errorf("bootstrap: host workspace %q is not a directory", hostAbs)
	}

	probe, probeErr := os.CreateTemp(hostAbs, ".naoki-mount-probe-*")
	if probeErr != nil {
		return output.Mount{}, fmt.Errorf("bootstrap: workspace sync probe create: %w", probeErr)
	}
	if probeErr = probe.Sync(); probeErr != nil {
		n := probe.Name()
		_ = probe.Close()
		_ = os.Remove(n)
		return output.Mount{}, fmt.Errorf("bootstrap: workspace fsync: %w", probeErr)
	}
	probeName := probe.Name()
	if err := probe.Close(); err != nil {
		_ = os.Remove(probeName)
		return output.Mount{}, fmt.Errorf("bootstrap: close sync probe: %w", err)
	}
	if err := os.Remove(probeName); err != nil {
		return output.Mount{}, fmt.Errorf("bootstrap: remove sync probe: %w", err)
	}

	return output.Mount{
		HostPath: hostAbs,
		Path:     mountPath,
		ReadOnly: cmd.ReadOnly,
	}, nil
}

func keepAliveShellCmd() []string {
	return []string{"/bin/sh", "-c", "while sleep 86400; do :; done"}
}

func stopTimeoutDefault(d time.Duration) time.Duration {
	if d <= 0 {
		return 5 * time.Second
	}
	return d
}
