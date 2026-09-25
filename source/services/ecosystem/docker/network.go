package docker

import (
	"github.com/docker/docker/api/types/container"
	"naokiagents/services/ecosystem/internal/pod"
)

// dockerNetworkMode translates the port-level NetworkMode into the value
// Docker expects on HostConfig.NetworkMode. Bridge resolves to the
// configured network name (typically "bridge"); none and host map directly.
func dockerNetworkMode(mode pod.NetMode, networkName string) container.NetworkMode {
	switch mode {
	case pod.NetNone:
		return container.NetworkMode("none")
	case pod.NetHost:
		return container.NetworkMode("host")
	case pod.NetBridge:
		if networkName == "" {
			return container.NetworkMode(defaultBridgeNetwork)
		}
		return container.NetworkMode(networkName)
	default:
		return container.NetworkMode("none")
	}
}
