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
	// OCIPullRegistryHost qualifies bare sha256:… digests on pull (e.g.
	// 127.0.0.1:5051). Empty skips qualification.
	OCIPullRegistryHost string
	// OCIPullRepository is the repository path paired with OCIPullRegistryHost
	// (e.g. naoki/naoki-build).
	OCIPullRepository string
	// DefaultWorkspaceImage is used when Boot/Create receives an empty Image
	// (evaluation clone workspaces). Empty falls back to [DefaultWorkspaceImage].
	DefaultWorkspaceImage string
	// DefaultCPUCores, DefaultMemoryBytes, DefaultDiskSizeBytes apply when boot
	// config Resources fields are zero.
	DefaultCPUCores      float64
	DefaultMemoryBytes   uint64
	DefaultDiskSizeBytes uint64
}

const defaultBridgeNetwork = "bridge"

func (c Config) withDefaults() Config {
	if c.NetworkName == "" {
		c.NetworkName = defaultBridgeNetwork
	}
	if c.DefaultWorkspaceImage == "" {
		c.DefaultWorkspaceImage = DefaultWorkspaceImage
	}
	if c.DefaultCPUCores == 0 {
		c.DefaultCPUCores = defaultWorkspaceCPUCores
	}
	if c.DefaultMemoryBytes == 0 {
		c.DefaultMemoryBytes = defaultWorkspaceMemory
	}
	if c.DefaultDiskSizeBytes == 0 {
		c.DefaultDiskSizeBytes = defaultWorkspaceDiskBytes
	}
	return c
}
