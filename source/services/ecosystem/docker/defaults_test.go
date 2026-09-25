package docker

import (
	"naokiagents/services/ecosystem/internal/pod"
	"testing"
)

func TestApplyEnvironmentDefaults_FillsWorkspaceBoot(t *testing.T) {
	cfg := applyEnvironmentDefaults(pod.Spec{}, Config{})
	if cfg.Image != DefaultWorkspaceImage {
		t.Fatalf("image = %q", cfg.Image)
	}
	if cfg.Resources.CPUCores != defaultWorkspaceCPUCores {
		t.Fatalf("cpu = %v", cfg.Resources.CPUCores)
	}
	if cfg.Resources.MemoryBytes != defaultWorkspaceMemory {
		t.Fatalf("memory = %d", cfg.Resources.MemoryBytes)
	}
	if cfg.Resources.DiskSizeBytes != defaultWorkspaceDiskBytes {
		t.Fatalf("disk = %d", cfg.Resources.DiskSizeBytes)
	}
}

func TestApplyEnvironmentDefaults_PreservesExplicit(t *testing.T) {
	in := pod.Spec{
		Image: "custom:1",
		Resources: pod.Limits{
			CPUCores:      4,
			MemoryBytes:   8,
			DiskSizeBytes: 16,
		},
	}
	cfg := applyEnvironmentDefaults(in, Config{})
	if cfg.Image != "custom:1" || cfg.Resources.CPUCores != 4 {
		t.Fatalf("explicit values overwritten: %+v", cfg)
	}
}
