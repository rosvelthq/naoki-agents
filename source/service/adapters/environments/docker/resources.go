package docker

import (
	"strconv"

	"github.com/docker/docker/api/types/container"
	"naokiagents/service/core/ports/output"
)

func setResourceLimits(host *container.HostConfig, lim output.ResourceLimits) {
	if lim.CPUCores > 0 {
		host.Resources.NanoCPUs = int64(lim.CPUCores * 1e9)
	}
	if lim.MemoryBytes > 0 {
		host.Resources.Memory = int64(lim.MemoryBytes)
	}
	if lim.DiskSizeBytes > 0 {
		if host.StorageOpt == nil {
			host.StorageOpt = make(map[string]string)
		}
		host.StorageOpt["size"] = strconv.FormatUint(lim.DiskSizeBytes, 10)
	}
}
