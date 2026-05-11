package output

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"
)

// ContainerRuntime runs jobs inside isolated containers. Implementations must
// guarantee that a container's filesystem, network, and process namespaces are
// disjoint from the host and from other containers.
//
// Additionally, implementations MUST ensure that containers belonging to
// different jobs (different [ContainerConfig.JobID]) cannot reach each other
// over the container network when [NetworkBridge] is used. Containers sharing
// a JobID may be mutually reachable. Cross-job isolation is enforced at
// L2/L3 by the adapter (per-job bridge), not by host firewall policy.
//
// All methods are safe to call concurrently on different containerIDs. Methods
// on the same containerID are not guaranteed to be concurrency-safe — callers
// serialize per-container operations.
type ContainerRuntime interface {
	// Create provisions a container from cfg but does not start it. Returns a
	// stable containerID usable with every other method. The image referenced
	// by cfg.Image is pulled if not already present locally.
	Create(ctx context.Context, cfg ContainerConfig) (containerID string, err error)

	// Start runs the container's entrypoint. Idempotent on an already-running
	// container (returns nil).
	Start(ctx context.Context, containerID string) error

	// Exec runs command inside an already-started container and returns its
	// output buffered. workdir is interpreted inside the container; empty
	// means the image's default working directory. Returns an ExecResult
	// even when the command exits non-zero; err is non-nil only for infra
	// failures (runtime unavailable, container gone, etc.).
	Exec(ctx context.Context, containerID string, command []string, workdir string) (ExecResult, error)

	// Stop sends SIGTERM, waits timeout, then SIGKILL. Idempotent on a
	// container that has already exited.
	Stop(ctx context.Context, containerID string, timeout time.Duration) error

	// Remove deletes the container and its writable layer. Must be preceded
	// by Stop (or the container must have exited on its own). Idempotent on
	// a missing container — returns nil, not ErrContainerNotFound, so that
	// cleanup paths can call Remove unconditionally.
	Remove(ctx context.Context, containerID string) error

	// CopyTo copies a file or directory from the host into the container.
	// containerPath must be inside a mounted volume declared in
	// ContainerConfig.Mounts; copying to arbitrary paths is not supported
	// and returns ErrPathNotMounted.
	CopyTo(ctx context.Context, containerID, hostPath, containerPath string) error

	// CopyFrom copies a file or directory from the container to the host.
	// The same mount constraint as CopyTo applies.
	CopyFrom(ctx context.Context, containerID, containerPath, hostPath string) error

	// Logs returns readers over the container's persisted stdout and stderr.
	// Readers outlive the container (they remain valid after Remove) so that
	// callers can collect logs post-mortem. Callers close both readers.
	Logs(ctx context.Context, containerID string) (stdout io.ReadCloser, stderr io.ReadCloser, err error)

	// List returns metadata for every container whose labels contain every
	// key=value pair in selector. An empty selector matches all containers.
	// Callers use this to sweep leaks by label — the reaper
	// (plan 04 § Step 4) filters by `naoki.job_id=<id>`. The returned slice
	// is a snapshot; implementations may reuse the backing array after the
	// call returns — callers must copy if they need to retain entries.
	List(ctx context.Context, selector map[string]string) ([]ContainerInfo, error)
}

// ContainerInfo describes one container visible to [ContainerRuntime.List].
type ContainerInfo struct {
	ID        string
	Labels    map[string]string
	CreatedAt time.Time
}

// ContainerConfig describes a container to be created. Zero values follow the
// documentation on each field (e.g. an empty NetworkMode is invalid — callers
// must set one explicitly).
type ContainerConfig struct {
	// Image is an OCI reference, e.g. "ghcr.io/naoki/env-abc123@sha256:...".
	// Digests are preferred over tags for reproducibility.
	Image string

	// Command, when non-empty, overrides the image's entrypoint/cmd.
	Command []string

	// Mounts are bind mounts from host paths to container paths. The adapter
	// is responsible for ensuring the host paths exist and are readable.
	Mounts []Mount

	// Ports are only honored when NetworkMode == NetworkBridge. Ignored
	// otherwise.
	Ports []PortMapping

	// Env is passed to the container process. Values are not interpolated.
	Env map[string]string

	// WorkingDir is the initial working directory inside the container.
	// Empty means the image's default.
	WorkingDir string

	// Resources caps host resources the container may consume. See
	// ResourceLimits for zero-value semantics.
	Resources ResourceLimits

	// NetworkMode selects the container's network configuration. Required.
	NetworkMode NetworkMode

	// Labels are stamped on the container for ops visibility and filtered
	// cleanup. Consumers conventionally set "naoki.project_id" and
	// "naoki.job_id"; adapters do not interpret labels beyond attaching
	// them to the underlying runtime object.
	Labels map[string]string

	// JobID scopes the container's private network. Containers sharing a
	// JobID share an L2 bridge; containers with different JobIDs cannot
	// reach each other over the container network.
	//
	// Required when [NetworkMode] == [NetworkBridge] — Create returns
	// [ErrJobIDRequiredForBridge] if missing. Ignored (but not rejected)
	// for [NetworkNone] and [NetworkHost] so that non-bridge workloads do
	// not carry meaningless JobIDs.
	JobID string
}

// Mount describes a filesystem attachment to a container.
//
// When Ephemeral is false (default), the runtime creates a host bind mount
// using HostPath as the source. When Ephemeral is true, the runtime
// provisions container-managed ephemeral storage (anonymous volume for
// read-write, tmpfs for read-only) and HostPath is ignored. Ephemeral
// storage is destroyed with the container and never touches the host
// filesystem, making it portable across Docker Desktop, bare Linux, and
// ECS/Fargate task environments.
type Mount struct {
	HostPath      string
	ContainerPath string
	ReadOnly      bool
	Ephemeral     bool
}

// PortMapping exposes a container port on the host. Only meaningful when
// NetworkMode == NetworkBridge.
type PortMapping struct {
	HostPort      uint16
	ContainerPort uint16
	Protocol      string // "tcp" or "udp"
}

// ResourceLimits caps host resources the container may consume. A zero value
// for any field means "no explicit limit" on that dimension; the adapter may
// still impose a default, documented per adapter.
type ResourceLimits struct {
	// CPUCores is a fractional CPU budget, e.g. 2.0 means two full cores.
	CPUCores float64

	// MemoryBytes is the hard memory cap.
	MemoryBytes uint64

	// DiskSizeBytes is the maximum size of the container's writable layer,
	// enforced by the snapshotter's quota. It does not throttle I/O rate.
	DiskSizeBytes uint64
}

// NetworkMode selects the container's network configuration.
type NetworkMode string

const (
	// NetworkNone gives the container no network interfaces beyond loopback.
	NetworkNone NetworkMode = "none"

	// NetworkBridge puts the container on an adapter-managed bridge; port
	// mappings in ContainerConfig.Ports are honored.
	NetworkBridge NetworkMode = "bridge"

	// NetworkHost shares the host's network namespace. Discouraged — it
	// defeats network isolation — but kept for debugging and parity with
	// other container runtimes.
	NetworkHost NetworkMode = "host"
)

// Validate reports whether n is one of the defined NetworkMode constants.
func (n NetworkMode) Validate() error {
	switch n {
	case NetworkNone, NetworkBridge, NetworkHost:
		return nil
	default:
		return fmt.Errorf("invalid network mode %q", string(n))
	}
}

// ExecResult is the buffered output of a completed Exec call. It is returned
// even when ExitCode is non-zero.
type ExecResult struct {
	ExitCode int
	Stdout   string
	Stderr   string
}

// Sentinel errors returned by ContainerRuntime implementations. Adapters wrap
// underlying runtime errors with these so callers can branch with errors.Is.
var (
	// ErrContainerNotFound indicates the containerID does not name a known
	// container. Remove does not return this error (it is idempotent).
	ErrContainerNotFound = errors.New("container not found")

	// ErrImageNotFound indicates the configured image could not be pulled
	// or located in the local content store.
	ErrImageNotFound = errors.New("image not found")

	// ErrPathNotMounted is returned by CopyTo/CopyFrom when the container
	// path is not inside any of ContainerConfig.Mounts.
	ErrPathNotMounted = errors.New("path is not inside a mounted volume")

	// ErrResourceExhausted indicates the host cannot satisfy the requested
	// ResourceLimits (insufficient CPU, memory, or disk).
	ErrResourceExhausted = errors.New("host resources exhausted")

	// ErrRuntimeUnavailable indicates the underlying runtime (containerd,
	// Docker daemon, etc.) is unreachable or unhealthy.
	ErrRuntimeUnavailable = errors.New("container runtime unavailable")

	// ErrJobIDRequiredForBridge is returned by Create when [NetworkBridge]
	// is selected without a [ContainerConfig.JobID]. Every bridge container
	// must be scoped to a job network; a missing JobID would attach it to
	// an ambient bridge and silently break the cross-job isolation
	// guarantee in the port doc.
	ErrJobIDRequiredForBridge = errors.New("JobID is required for NetworkBridge")

	// ErrInfrastructure indicates a transient infrastructure failure
	// (database connection, network blip, etc.) that should trigger a
	// retry rather than a terminal failure.
	ErrInfrastructure = errors.New("infrastructure failure")
)
