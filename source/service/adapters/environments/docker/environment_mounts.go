package docker

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"naokiagents/service/core/ports/output"
)

const platformWorkspaceMount = "/workspace"

const defaultDaemonControlSocket = "/var/run/docker.sock"

// DefaultEnvironmentDaemonSocketMount is the read-only host daemon socket bind
// used when INTERNAL__ENVIRONMENT__MOUNT_DOCKER_SOCKET is enabled for local environments.
func DefaultEnvironmentDaemonSocketMount() HostBindMount {
	return HostBindMount{
		HostPath:      defaultDaemonControlSocket,
		ContainerPath: defaultDaemonControlSocket,
		ReadOnly:      true,
	}
}

const defaultEnvironmentDockerWorkspaceRoot = "/tmp/naoki-environment-workspaces"

func applyEnvironmentDockerHostWorkspace(cfg output.EnvironmentConfig, rt Config) (output.EnvironmentConfig, error) {
	if cfg.Labels["naoki.phase"] != "environment" || !environmentDockerSocketEnabled(rt.EnvironmentHostBindMounts) {
		return cfg, nil
	}
	if !environmentServiceNeedsDockerHostWorkspace(cfg.Labels) {
		return cfg, nil
	}
	jobID := strings.TrimSpace(cfg.JobID)
	if jobID == "" {
		return cfg, nil
	}
	root := strings.TrimSpace(rt.EnvironmentDockerWorkspaceRoot)
	if root == "" {
		root = defaultEnvironmentDockerWorkspaceRoot
	}
	hostPath := filepath.Join(root, jobID)
	if err := os.MkdirAll(hostPath, 0o755); err != nil {
		return cfg, fmt.Errorf("environment docker workspace %q: %w", hostPath, err)
	}

	mounts := make([]output.Mount, 0, len(cfg.Mounts)+1)
	for _, m := range cfg.Mounts {
		if m.Ephemeral && m.Path == platformWorkspaceMount {
			continue
		}
		mounts = append(mounts, m)
	}
	mounts = append(mounts, output.Mount{
		HostPath: hostPath,
		Path:     hostPath,
	})
	cfg.Mounts = mounts
	cfg.WorkingDir = hostPath
	if cfg.Env == nil {
		cfg.Env = map[string]string{}
	}
	cfg.Env["NAOKI_WORKDIR"] = hostPath
	return cfg, nil
}

func environmentDockerSocketEnabled(extra []HostBindMount) bool {
	for _, m := range extra {
		if strings.TrimSpace(m.ContainerPath) == defaultDaemonControlSocket {
			return true
		}
	}
	return false
}

func environmentServiceNeedsDockerHostWorkspace(labels map[string]string) bool {
	if labels == nil {
		return false
	}
	svc := strings.TrimSpace(labels["naoki.service"])
	return strings.HasSuffix(svc, "-backend")
}

func applyEnvironmentHostBindMounts(cfg output.EnvironmentConfig, extra []HostBindMount) output.EnvironmentConfig {
	if len(extra) == 0 || cfg.Labels["naoki.phase"] != "environment" {
		return cfg
	}
	for _, m := range extra {
		host := strings.TrimSpace(m.HostPath)
		target := strings.TrimSpace(m.ContainerPath)
		if host == "" || target == "" {
			continue
		}
		cfg.Mounts = append(cfg.Mounts, output.Mount{
			HostPath: host,
			Path:     target,
			ReadOnly: m.ReadOnly,
		})
	}
	return cfg
}
