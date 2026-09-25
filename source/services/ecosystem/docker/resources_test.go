package docker

import (
	"testing"

	"github.com/docker/docker/api/types/container"
	"naokiagents/services/ecosystem/internal/pod"
)

func TestSetResourceLimits_AppliesCPUAndMemoryOnly(t *testing.T) {
	host := &container.HostConfig{}
	setResourceLimits(host, pod.Limits{
		CPUCores:      1.5,
		MemoryBytes:   512 << 20,
		DiskSizeBytes: 2 << 30,
	})
	if host.Resources.NanoCPUs != int64(1.5*1e9) {
		t.Fatalf("NanoCPUs = %d", host.Resources.NanoCPUs)
	}
	if host.Resources.Memory != 512<<20 {
		t.Fatalf("Memory = %d", host.Resources.Memory)
	}
	if len(host.StorageOpt) != 0 {
		t.Fatalf("StorageOpt = %v; disk must not become --storage-opt", host.StorageOpt)
	}
}
