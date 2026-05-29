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
	// NetworkName is the fallback bridge when not using [EnvironmentsGroup].
	// Session workloads use per-job networks njob-<jobID> via EnvironmentsGroup.Boot.
	NetworkName string
	// Labels are stamped on every container created by this runtime,
	// merged with per-environment labels from the boot config.
	Labels map[string]string
	// TargetPlatform pins the OCI platform passed to image pulls
	// (e.g. "linux/amd64"). Empty uses the daemon's host platform.
	TargetPlatform string
	// ImageRefHost and ImageRefRepo format digest-only refs from repo builds
	// into pullable OCI references (host/repo@sha256:…). Empty leaves Image as-is.
	ImageRefHost string
	ImageRefRepo string
}

const defaultBridgeNetwork = "bridge"

func (c Config) withDefaults() Config {
	if c.NetworkName == "" {
		c.NetworkName = defaultBridgeNetwork
	}
	return c
}
