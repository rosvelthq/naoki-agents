package docker

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"naokiagents/services/ecosystem/internal/pod"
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

func applyEnvironmentDockerHostWorkspace(cfg pod.Spec, rt Config) (pod.Spec, error) {
	if cfg.Labels["naoki.phase"] != "environment" || !environmentDockerSocketEnabled(rt.EnvironmentHostBindMounts) {
		return cfg, nil
	}
	if !environmentServiceNeedsDockerHostWorkspace(cfg.Labels) {
		return cfg, nil
	}
	jobID := strings.TrimSpace(string(cfg.EcosystemID))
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

	mounts := make([]pod.Mount, 0, len(cfg.Mounts)+1)
	for _, m := range cfg.Mounts {
		if m.Ephemeral && m.Path == platformWorkspaceMount {
			continue
		}
		mounts = append(mounts, m)
	}
	mounts = append(mounts, pod.Mount{
		HostPath: hostPath,
		Path:     hostPath,
	})
	cfg.Mounts = mounts
	cfg.WorkingDir = hostPath
	if cfg.Variables == nil {
		cfg.Variables = map[string]string{}
	}
	cfg.Variables["NAOKI_WORKDIR"] = hostPath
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

func applyEnvironmentHostBindMounts(cfg pod.Spec, extra []HostBindMount) pod.Spec {
	if len(extra) == 0 || cfg.Labels["naoki.phase"] != "environment" {
		return cfg
	}
	for _, m := range extra {
		host := strings.TrimSpace(m.HostPath)
		target := strings.TrimSpace(m.ContainerPath)
		if host == "" || target == "" {
			continue
		}
		cfg.Mounts = append(cfg.Mounts, pod.Mount{
			HostPath: host,
			Path:     target,
			ReadOnly: m.ReadOnly,
		})
	}
	return cfg
}
