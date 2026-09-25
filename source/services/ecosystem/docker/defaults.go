package docker

import (
	"strings"

	"naokiagents/services/ecosystem/internal/pod"
)

const (
	DefaultWorkspaceImage     = "docker.io/library/alpine:3.20"
	defaultWorkspaceCPUCores  = 1.0
	defaultWorkspaceMemory    = 1 << 30
	defaultWorkspaceDiskBytes = 2 << 30
)

func applyEnvironmentDefaults(cfg pod.Spec, dc Config) pod.Spec {
	dc = dc.withDefaults()
	if strings.TrimSpace(cfg.Image) == "" {
		cfg.Image = dc.DefaultWorkspaceImage
	}
	if cfg.Resources.CPUCores == 0 {
		cfg.Resources.CPUCores = dc.DefaultCPUCores
	}
	if cfg.Resources.MemoryBytes == 0 {
		cfg.Resources.MemoryBytes = dc.DefaultMemoryBytes
	}
	if cfg.Resources.DiskSizeBytes == 0 {
		cfg.Resources.DiskSizeBytes = dc.DefaultDiskSizeBytes
	}
	return cfg
}
