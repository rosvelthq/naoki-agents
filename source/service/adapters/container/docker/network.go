package docker

import (
	"github.com/docker/docker/api/types/container"
	"naokiagents/service/core/ports/output"
)

// dockerNetworkMode translates the port-level NetworkMode into the value
// Docker expects on HostConfig.NetworkMode. Bridge resolves to the
// configured network name (typically "bridge"); none and host map directly.
func dockerNetworkMode(mode output.NetworkMode, networkName string) container.NetworkMode {
	switch mode {
	case output.NetworkNone:
		return container.NetworkMode("none")
	case output.NetworkHost:
		return container.NetworkMode("host")
	case output.NetworkBridge:
		if networkName == "" {
			return container.NetworkMode(defaultBridgeNetwork)
		}
		return container.NetworkMode(networkName)
	default:
		return container.NetworkMode("none")
	}
}
