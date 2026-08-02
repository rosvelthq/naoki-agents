package output

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// EnvironmentsGroup manages isolated execution environments for one
// orchestration session (e.g. one ticket execution attempt, or one nkfile up).
// One Environment is booted per repository key; all environments in the group
// share the same opaque group scope id ([EnvironmentConfig.JobID]) for network isolation.
type EnvironmentsGroup interface {
	// Boot provisions and starts an environment for key. Returns an error if
	// key is already booted in this group.
	Boot(ctx context.Context, key string, config EnvironmentConfig) (Environment, error)

	// Get returns the environment booted for key.
	Get(key string) (Environment, error)

	// Environments returns every environment currently in the group.
	Environments() map[string]Environment

	// Release drops management of key without stopping its container. The
	// environment must have been booted in this group. Used when a container
	// outlives the job that provisioned it (e.g. environment boot).
	Release(key string) error

	// Disconnect stops and removes all environments and releases group-level
	// resources (e.g. per-job network).
	Disconnect() error
}

// Environment is one isolated execution environment where agent tools run
// commands. File I/O happens only via Exec — no host copy methods.
type Environment interface {
	// Name returns the environment's stable identifier (adapter-defined).
	Name() string

	// Config returns the configuration used to boot this environment.
	Config() EnvironmentConfig

	// Exec runs command inside the environment. workdir is inside the
	// environment; empty means the image default. Returns ExecResult even on
	// non-zero exit; err is non-nil only for infrastructure failures.
	Exec(ctx context.Context, command []string, workdir string) (ExecResult, error)

	// Status reports whether the environment is active or disconnected.
	Status() EnvironmentStatus

	// Disconnect stops and removes this environment. Group-level teardown is
	// coordinated by EnvironmentsGroup.Disconnect.
	Disconnect() error
}

// EnvironmentConfig describes an environment to boot. Zero NetworkMode is
// invalid — callers must set one explicitly.
type EnvironmentConfig struct {
	// Image is an OCI reference, e.g. "ghcr.io/naoki/env-abc123@sha256:...".
	Image string

	// Command, when non-empty, overrides the image entrypoint/cmd.
	Command []string

	// Mounts attach filesystem paths into the environment.
	Mounts []Mount

	// Ports are reserved for future host publish; leave empty in v1.
	Ports []PortMapping

	// Env is passed to the environment process. Values are not interpolated.
	Env map[string]string

	// WorkingDir is the initial working directory inside the environment.
	WorkingDir string

	// Resources caps host resources the environment may consume.
	Resources ResourceLimits

	// NetworkMode selects connectivity: none, bridge, or host.
	NetworkMode NetworkMode

	// Labels are stamped for ops visibility and filtered cleanup.
	Labels map[string]string

	// JobID is an opaque environment-group scope id used when NetworkMode is
	// bridge (Docker network/container names derive from it). Required for
	// bridge — Boot returns ErrJobIDRequiredForBridge if missing. Ignored for
	// none and host. Callers may pass a job id (Naoki API) or any other group
	// id (e.g. nkfile session); the adapter does not interpret the value.
	JobID string

	// NetworkAliases are extra DNS names on the bridge network endpoint. When
	// non-empty the Docker adapter uses these as endpoint aliases (deduped) and
	// always includes the Boot key. Empty means alias = Boot key only.
	NetworkAliases []string
}

// EnvironmentStatus reports whether an environment is usable.
type EnvironmentStatus string

const (
	EnvironmentActive       EnvironmentStatus = "ACTIVE"
	EnvironmentDisconnected EnvironmentStatus = "DISCONNECTED"
)

// EnvironmentID is an opaque adapter-internal identifier.
type EnvironmentID string

// EnvironmentInfo describes one environment for listing or diagnostics.
type EnvironmentInfo struct {
	ID     EnvironmentID
	Key    string
	Labels map[string]string
}

// EnvironmentsProvider is the sole port for isolated execution environments.
// Session workloads use [NewGroup]; maintenance (reaper) uses [List], [Remove],
// [ExecContainer], and [PruneOrphanJobNetworks].
type EnvironmentsProvider interface {
	NewGroup() EnvironmentsGroup
	List(ctx context.Context, labelSelector map[string]string) ([]ListedEnvironment, error)
	Remove(ctx context.Context, id string) error
	// ExecContainer runs command in an existing container by adapter id.
	ExecContainer(ctx context.Context, containerID string, command []string, workdir string) (ExecResult, error)
	// ContainerReachableAddr returns host:port dialable from the API process for
	// a workload in the given group scope ([EnvironmentConfig.JobID]).
	ContainerReachableAddr(ctx context.Context, containerID, jobID string, port int) (string, error)
	// CopyPath copies a directory tree from one container to another, replacing
	// the destination path. It is how a candidate environment inherits the live
	// one's working tree instead of re-cloning it: the copy carries the exact
	// state, committed or not, which is the point.
	//
	// The bytes stream through the API process without being buffered whole, so
	// a large tree costs time rather than memory.
	CopyPath(ctx context.Context, srcContainerID, dstContainerID, path string) error
	// PruneOrphanJobNetworks removes unused per-group bridge networks created
	// by this provider (adapter-defined name prefix).
	PruneOrphanJobNetworks(ctx context.Context) error
	Close() error
}

// EnvironmentExistenceReader is an optional provider capability used to reconcile
// application rows with the infrastructure control plane. It reports whether the
// provider still owns the environment group; it does not health-check the workload or
// call any route exposed by the user's application.
type EnvironmentExistenceReader interface {
	EnvironmentExists(ctx context.Context, environmentID string) (bool, error)
}

// ListedEnvironment is a snapshot row from [EnvironmentsProvider.List].
type ListedEnvironment struct {
	ID        string
	Labels    map[string]string
	CreatedAt time.Time
}

// Mount describes a filesystem attachment to an environment.
//
// When Ephemeral is false (default), the adapter creates a host bind mount
// using HostPath as the source. When Ephemeral is true, the adapter
// provisions environment-managed ephemeral storage (anonymous volume for
// read-write, tmpfs for read-only) and HostPath is ignored. Ephemeral
// storage is destroyed with the environment and never touches the host
// filesystem.
type Mount struct {
	HostPath  string
	Path      string
	ReadOnly  bool
	Ephemeral bool
}

// PortMapping exposes a port inside the environment on the host. Only
// meaningful when NetworkMode == NetworkBridge.
type PortMapping struct {
	HostPort        uint16
	EnvironmentPort uint16
	Protocol        string // "tcp" or "udp"
}

// ResourceLimits caps host resources the environment may consume. A zero value
// for any field means "no explicit limit" on that dimension; the adapter may
// still impose a default, documented per adapter.
type ResourceLimits struct {
	// CPUCores is a fractional CPU budget, e.g. 2.0 means two full cores.
	CPUCores float64

	// MemoryBytes is the hard memory cap.
	MemoryBytes uint64

	// DiskSizeBytes is the maximum size of the environment writable layer quota.
	DiskSizeBytes uint64
}

// NetworkMode selects the environment network configuration.
type NetworkMode string

const (
	// NetworkNone gives the environment no external network beyond loopback.
	NetworkNone NetworkMode = "none"

	// NetworkBridge attaches the environment to a per-group isolated network when
	// [EnvironmentConfig.JobID] is set. [EnvironmentConfig.Ports] are ignored in v1.
	NetworkBridge NetworkMode = "bridge"

	// NetworkHost shares the host network namespace. Discouraged for isolation.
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

// Sentinel errors returned by environment adapters. Callers branch with errors.Is.
var (
	// ErrEnvironmentNotFound indicates the environment id does not name a known
	// environment. Remove does not return this error (it is idempotent).
	ErrEnvironmentNotFound = errors.New("environment not found")

	// ErrImageNotFound indicates the configured image could not be pulled
	// or located in the local content store.
	ErrImageNotFound = errors.New("image not found")

	// ErrResourceExhausted indicates the host cannot satisfy the requested
	// ResourceLimits (insufficient CPU, memory, or disk).
	ErrResourceExhausted = errors.New("host resources exhausted")

	// ErrRuntimeUnavailable indicates the environments backend is unreachable.
	ErrRuntimeUnavailable = errors.New("environments provider unavailable")

	// ErrJobIDRequiredForBridge is returned by Boot when [NetworkBridge]
	// is selected without an [EnvironmentConfig.JobID].
	ErrJobIDRequiredForBridge = errors.New("JobID is required for NetworkBridge")

	// ErrEnvironmentGroupDisconnected is returned by Boot after
	// [EnvironmentsGroup.Disconnect] has been called on the group.
	ErrEnvironmentGroupDisconnected = errors.New("environments group disconnected")

	// ErrInfrastructure indicates a transient infrastructure failure.
	ErrInfrastructure = errors.New("infrastructure failure")
)
