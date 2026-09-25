package docker

import (
	"github.com/docker/docker/api/types/container"
	"naokiagents/services/ecosystem/internal/pod"
)

func setResourceLimits(host *container.HostConfig, lim pod.Limits) {
	if lim.CPUCores > 0 {
		host.Resources.NanoCPUs = int64(lim.CPUCores * 1e9)
	}
	if lim.MemoryBytes > 0 {
		host.Resources.Memory = int64(lim.MemoryBytes)
	}
	// DiskSizeBytes is intentionally not applied. --storage-opt size= only
	// works on overlay2 over xfs with pquota; everywhere else the daemon
	// either ignores it (Desktop) or refuses the create (GHA runners). The
	// driver does not declare CapDiskLimit for that reason — writing the
	// option anyway turned "no promise" into UNAVAILABLE on every boot.
}
