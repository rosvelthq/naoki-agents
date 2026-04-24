package kata

import (
	"os"
	"path/filepath"
	"runtime"
)

const (
	envContainerdAddress = "NAOKI_CONTAINERD_ADDRESS"
	envContainerPlatform = "NAOKI_CONTAINER_PLATFORM"

	// DefaultNamespace is the containerd namespace used when Config.Namespace is empty.
	DefaultNamespace = "naoki"
	// DefaultSocketPath is the default containerd Unix socket on Linux.
	DefaultSocketPath = "/run/containerd/containerd.sock"

	defaultSnapshotter = "overlayfs"
	defaultRuntimeName = "io.containerd.kata.v2"
)

// Config holds containerd client settings for the Kata-backed runtime.
type Config struct {
	// Address is the containerd gRPC socket path. Empty uses NAOKI_CONTAINERD_ADDRESS,
	// then the default Linux socket path.
	Address string
	// Namespace is the containerd namespace for objects created by this runtime.
	Namespace string
	// Snapshotter selects the snapshotter used for image unpack and rootfs.
	Snapshotter string
	// RuntimeName is the containerd runtime handler (shim) name.
	RuntimeName string
	// LogsDir is the directory where persisted stdout/stderr will be stored (C5).
	LogsDir string
	// TargetPlatform is the OCI platform passed to oci.WithDefaultSpecForPlatform
	// (e.g. linux/arm64). Containers always run Linux under Kata; this must match
	// the guest image architecture even when the adapter process runs on macOS.
	TargetPlatform string
}

func (c Config) withDefaults() Config {
	if c.Address == "" {
		if v := os.Getenv(envContainerdAddress); v != "" {
			c.Address = v
		} else {
			c.Address = DefaultSocketPath
		}
	}
	if c.Namespace == "" {
		c.Namespace = DefaultNamespace
	}
	if c.Snapshotter == "" {
		c.Snapshotter = defaultSnapshotter
	}
	if c.RuntimeName == "" {
		c.RuntimeName = defaultRuntimeName
	}
	if c.LogsDir == "" {
		// When the service and containerd live on different kernels (dev
		// setup: service on macOS, containerd in a Lima VM), this path
		// must be inside a filesystem both sides can see. Prefer an
		// explicit NAOKI_KATA_LOGS_DIR, then fall back to ~/.naoki/kata-logs
		// (which the Lima templates mount writable), and only as a last
		// resort use os.TempDir() — which only works when service +
		// containerd share a kernel.
		if v := os.Getenv("NAOKI_KATA_LOGS_DIR"); v != "" {
			c.LogsDir = v
		} else if home, err := os.UserHomeDir(); err == nil && home != "" {
			c.LogsDir = filepath.Join(home, ".naoki", "kata-logs")
		} else {
			c.LogsDir = filepath.Join(os.TempDir(), "naoki-kata-logs")
		}
	}
	if c.TargetPlatform == "" {
		if v := os.Getenv(envContainerPlatform); v != "" {
			c.TargetPlatform = v
		} else {
			c.TargetPlatform = defaultLinuxPlatformForSpecs()
		}
	}
	return c
}

func defaultLinuxPlatformForSpecs() string {
	if runtime.GOARCH == "amd64" {
		return "linux/amd64"
	}
	return "linux/arm64"
}
