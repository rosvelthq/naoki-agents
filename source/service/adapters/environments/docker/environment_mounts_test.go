package docker

import (
	"os"
	"path/filepath"
	"testing"

	"naokiagents/service/core/ports/output"
)

func TestApplyEnvironmentHostBindMounts(t *testing.T) {
	extra := []HostBindMount{DefaultEnvironmentDaemonSocketMount()}

	execCfg := output.EnvironmentConfig{
		Labels: map[string]string{"naoki.phase": "execution"},
		Mounts: []output.Mount{{Path: "/workspace", Ephemeral: true}},
	}
	if got := applyEnvironmentHostBindMounts(execCfg, extra); len(got.Mounts) != 1 {
		t.Fatalf("execution: mounts=%d want 1", len(got.Mounts))
	}

	environmentCfg := output.EnvironmentConfig{
		Labels: map[string]string{"naoki.phase": "environment"},
		Mounts: []output.Mount{{Path: "/workspace", Ephemeral: true}},
	}
	got := applyEnvironmentHostBindMounts(environmentCfg, extra)
	if len(got.Mounts) != 2 {
		t.Fatalf("environment: mounts=%d want 2", len(got.Mounts))
	}
	sock := got.Mounts[1]
	if sock.HostPath != defaultDaemonControlSocket || sock.Path != defaultDaemonControlSocket || !sock.ReadOnly {
		t.Fatalf("socket mount: %+v", sock)
	}
}

func TestApplyEnvironmentDockerHostWorkspace(t *testing.T) {
	root := t.TempDir()
	rt := Config{
		EnvironmentHostBindMounts:      []HostBindMount{DefaultEnvironmentDaemonSocketMount()},
		EnvironmentDockerWorkspaceRoot: root,
	}
	cfg := output.EnvironmentConfig{
		JobID: "environment-1",
		Labels: map[string]string{
			"naoki.phase":   "environment",
			"naoki.service": "nsb-environment-backend",
		},
		Mounts: []output.Mount{{Path: platformWorkspaceMount, Ephemeral: true}},
	}
	got, err := applyEnvironmentDockerHostWorkspace(cfg, rt)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	wantPath := filepath.Join(root, "environment-1")
	if got.WorkingDir != wantPath {
		t.Fatalf("WorkingDir=%q want %q", got.WorkingDir, wantPath)
	}
	if len(got.Mounts) != 1 {
		t.Fatalf("mounts=%d want 1", len(got.Mounts))
	}
	m := got.Mounts[0]
	if m.HostPath != wantPath || m.Path != wantPath {
		t.Fatalf("workspace mount: %+v", m)
	}
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatalf("host dir: %v", err)
	}

	frontend := output.EnvironmentConfig{
		JobID: "environment-1",
		Labels: map[string]string{
			"naoki.phase":   "environment",
			"naoki.service": "nsb-environment-frontend",
		},
		Mounts: []output.Mount{{Path: platformWorkspaceMount, Ephemeral: true}},
	}
	unchanged, err := applyEnvironmentDockerHostWorkspace(frontend, rt)
	if err != nil {
		t.Fatalf("frontend: %v", err)
	}
	if unchanged.WorkingDir != "" || len(unchanged.Mounts) != 1 || !unchanged.Mounts[0].Ephemeral {
		t.Fatalf("frontend should keep ephemeral workspace: %+v", unchanged)
	}
}
