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
	// Session workloads use per-group networks
	// <ResourceNamePrefix><groupID> via EnvironmentsGroup.Boot.
	NetworkName string
	// ResourceNamePrefix is prepended to Docker network and container names for
	// bridge groups (e.g. "njob-" for the Naoki API, "nkfile-" for the CLI).
	// Empty falls back to [DefaultResourceNamePrefix]. A trailing "-" is added
	// when missing.
	ResourceNamePrefix string
	// Labels are stamped on every container created by this runtime,
	// merged with per-environment labels from the boot config.
	Labels map[string]string
	// TargetPlatform pins the OCI platform passed to image pulls
	// (e.g. "linux/amd64"). Empty uses the daemon's host platform.
	TargetPlatform string
	// OCIPullRegistryHost qualifies bare sha256:… digests on pull (e.g.
	// 127.0.0.1:11032). Empty skips qualification.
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
	// EnvironmentHostBindMounts are appended to environment workloads only (label
	// naoki.phase=environment). Adapter-local wiring; not part of NAOKIFILE.
	EnvironmentHostBindMounts []HostBindMount
	// EnvironmentDockerWorkspaceRoot is the host directory prefix for environment
	// backends that run sibling containers via the mounted Docker socket.
	// Each environment uses <root>/<jobID> bind-mounted at the identical path
	// so Supabase Studio can share supabase/snippets with the host daemon.
	EnvironmentDockerWorkspaceRoot string
}

// HostBindMount binds a host path into a container.
type HostBindMount struct {
	HostPath      string
	ContainerPath string
	ReadOnly      bool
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
