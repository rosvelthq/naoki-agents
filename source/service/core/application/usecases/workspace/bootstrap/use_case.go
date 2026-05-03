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

// UseCase boots a POSIX workspace container.
type UseCase struct {
	rt output.ContainerRuntime
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase wires the bootstrap orchestrator backed by rt.
func NewUseCase(rt output.ContainerRuntime) *UseCase {
	return &UseCase{rt: rt}
}

// Execute creates and starts the workspace container.
//
// When cmd.HostWorkspaceHostPath is non-empty the directory is bind-mounted
// into the container. When it is empty the runtime provisions ephemeral
// container-managed storage (anonymous volume or tmpfs depending on ReadOnly)
// with no host filesystem involvement — suitable for Docker, ECS, and CI.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if u == nil || u.rt == nil {
		return Response{}, fmt.Errorf("bootstrap: nil runtime")
	}
	mount := wshelpers.EffectiveWorkspaceMount(cmd.WorkspaceContainerMount)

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

	cfg := output.ContainerConfig{
		Image:       img,
		Command:     keepAliveShellCmd(),
		WorkingDir:  mount,
		Mounts:      []output.Mount{wsMount},
		Env:         env,
		Resources:   cmd.ResourceLimits,
		NetworkMode: cmd.NetworkMode,
		JobID:       strings.TrimSpace(cmd.JobID),
		Labels:      labels,
	}

	id, err := u.rt.Create(ctx, cfg)
	if err != nil {
		if !wsMount.Ephemeral && strings.Contains(strings.ToLower(err.Error()), "bind source path does not exist") {
			return Response{}, fmt.Errorf("%w (host mount source was %s — "+
				"on Docker Desktop ensure Settings → Resources → File sharing covers this subtree; "+
				"avoid iCloud-/network-backed directories for bind mounts)", err, wsMount.HostPath)
		}
		return Response{}, err
	}
	if err := u.rt.Start(ctx, id); err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = u.rt.Stop(cleanupCtx, id, stopTimeoutDefault(cmd.StopTimeout))
		_ = u.rt.Remove(cleanupCtx, id)
		return Response{}, err
	}

	grace := cmd.StopTimeout
	if grace <= 0 {
		grace = 5 * time.Second
	}

	return Response{Session: &Session{
		rt:             u.rt,
		containerID:    id,
		execWorkingDir: mount,
		stopGrace:      grace,
	}}, nil
}

// resolveMount builds the workspace Mount for cfg. An empty
// HostWorkspaceHostPath produces an ephemeral (container-managed) mount;
// a non-empty path produces a host bind mount after basic validation.
func (u *UseCase) resolveMount(cmd Command, containerPath string) (output.Mount, error) {
	hostRaw := filepath.Clean(strings.TrimSpace(cmd.HostWorkspaceHostPath))
	if hostRaw == "" || hostRaw == "." {
		return output.Mount{
			ContainerPath: containerPath,
			ReadOnly:      cmd.ReadOnly,
			Ephemeral:     true,
		}, nil
	}

	// Prefer filepath.Abs over EvalSymlinks: on macOS, EvalSymlinks commonly
	// expands /Users/... into /System/Volumes/Data/Users/..., which Docker
	// Desktop's file-share allowlist may not cover.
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

	// VirtioFS (Docker Desktop) occasionally races a freshly-created directory:
	// a synced file forces the filesystem to materialise before the daemon's
	// bind-source check runs.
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
		HostPath:      hostAbs,
		ContainerPath: containerPath,
		ReadOnly:      cmd.ReadOnly,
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
