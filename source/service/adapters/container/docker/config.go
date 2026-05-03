package docker

// Config holds Docker daemon connection settings. Empty values fall through
// to the SDK's environment-based defaults (DOCKER_HOST etc.).
type Config struct {
	// Host overrides DOCKER_HOST. Empty uses DOCKER_HOST or the default
	// Unix socket.
	Host string
	// APIVersion pins a specific Docker API version. Empty enables
	// version negotiation.
	APIVersion string
	// NetworkName is the bridge network attached for [output.NetworkBridge]
	// containers. Empty defaults to "bridge".
	NetworkName string
	// Labels are stamped on every container created by this runtime,
	// merged with the per-container labels from ContainerConfig.
	Labels map[string]string
	// TargetPlatform pins the OCI platform passed to image pulls
	// (e.g. "linux/amd64"). Empty uses the daemon's host platform.
	TargetPlatform string
}

const defaultBridgeNetwork = "bridge"

func (c Config) withDefaults() Config {
	if c.NetworkName == "" {
		c.NetworkName = defaultBridgeNetwork
	}
	return c
}
