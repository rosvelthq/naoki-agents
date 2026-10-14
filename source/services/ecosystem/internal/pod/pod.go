// Package pod is the data-plane port for isolated execution units (Pods)
// grouped in an Ecosystem on a Node. Product preview "Environment" lives elsewhere.
package pod

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"naokiagents/services/ecosystem"
)

// EcosystemID is the opaque isolation id for an Ecosystem (bridge/network scope).
type EcosystemID string

// EcosystemFactory creates live isolation domains.
type EcosystemFactory interface {
	NewEcosystem(id EcosystemID) Ecosystem
}

// Ecosystem is a live set of Pods sharing isolation (e.g. bridge network).
type Ecosystem interface {
	ID() EcosystemID
	Boot(ctx context.Context, key string, spec Spec) (Pod, error)
	Get(key string) (Pod, error)
	Pods() map[string]Pod
	Release(key string) error
	Disconnect() error
}

// Pod is one isolated unit (microVM | container | lambda).
type Pod interface {
	// Key is the primary service name used to Boot/Get within an Ecosystem.
	Key() string
	// Ref is the opaque runtime id for Operator (Exec/ReachableAddr/CopyPath)
	// and persisted endpoint ContainerRef. It is not the service Key.
	Ref() string
	Spec() Spec
	Exec(ctx context.Context, command []string, workdir string) (ExecResult, error)
	Status() Status
	Disconnect() error
}

// Reaper lists and removes pods / orphan nets (maintenance).
type Reaper interface {
	List(ctx context.Context, labelSelector map[string]string) ([]Listed, error)
	Remove(ctx context.Context, runtimeID string) error
	PruneOrphanNets(ctx context.Context) error
}

// Operator acts on already-running pods by runtime id.
type Operator interface {
	Exec(ctx context.Context, runtimeID string, command []string, workdir string) (ExecResult, error)
	ReachableAddr(ctx context.Context, runtimeID string, ecosystemID EcosystemID, port int) (string, error)
	CopyPath(ctx context.Context, srcID, dstID, path string) error
}

// Tools is an optional capability; wire it explicitly (do not scatter type-asserts).
type Tools interface {
	RunTool(ctx context.Context, name string, args json.RawMessage) (ToolResult, error)
}

// Terminals is the optional interactive terminal capability of a live Pod.
type Terminals interface {
	Terminal(ctx context.Context, opts ecosystem.TerminalOptions) (ecosystem.TerminalSession, error)
}

// TerminalOperator opens a terminal by runtime id when the bridge no longer
// retains the original Pod object.
type TerminalOperator interface {
	Terminal(ctx context.Context, runtimeID string, opts ecosystem.TerminalOptions) (ecosystem.TerminalSession, error)
}

// Driver is the adapter root: factory + reaper + operator + closer.
// Call sites should depend on the narrow ports, not Driver, when possible.
type Driver interface {
	EcosystemFactory
	Reaper
	Operator
	io.Closer
}

// Spec describes a Pod to boot.
// EcosystemID may be set when NewEcosystem("") was used; prefer NewEcosystem(id)
// and leave this empty. Bridge requires a non-empty id on the Ecosystem (or here).
type Spec struct {
	Image       string
	Command     []string
	Mounts      []Mount
	Ports       []PortMapping
	Variables   map[string]string
	WorkingDir  string
	Resources   Limits
	NetMode     NetMode
	Labels      map[string]string
	Aliases     []string
	EcosystemID EcosystemID
}

type Status string

const (
	StatusActive       Status = "ACTIVE"
	StatusDisconnected Status = "DISCONNECTED"
)

type Listed struct {
	ID        string
	Labels    map[string]string
	CreatedAt time.Time
}

type Mount struct {
	HostPath  string
	Path      string
	ReadOnly  bool
	Ephemeral bool
}

type PortMapping struct {
	HostPort uint16
	PodPort  uint16
	Protocol string
}

type Limits struct {
	CPUCores      float64
	MemoryBytes   uint64
	DiskSizeBytes uint64
}

type NetMode string

const (
	NetNone   NetMode = "none"
	NetBridge NetMode = "bridge"
	NetHost   NetMode = "host"
)

func (n NetMode) Validate() error {
	switch n {
	case NetNone, NetBridge, NetHost:
		return nil
	default:
		return fmt.Errorf("invalid net mode %q", string(n))
	}
}

// ExecResult and ToolResult are the contract's types, not copies of them.
//
// They were declared here first and services/ecosystem declared them again,
// field for field and tag for tag, because a new tree may not import a legacy
// one. Two identical structs in Go are still two types, so every value crossing
// between the trees needed a conversion — and a conversion is a place where a
// field can be dropped without the compiler noticing.
//
// The direction of the dependency is the one the migration allows: legacy may
// import new. So the definition moves to the contract and this becomes an alias,
// which makes the ~100 files that name pod.ExecResult name ecosystem.ExecResult
// without one of them changing. The alias is what lets the seam in
// core/application/unit point at the contract instead of at this package.
type ExecResult = ecosystem.ExecResult

// ToolResult is the outcome of an in-unit tool call. Alias for the same reason.
type ToolResult = ecosystem.ToolResult

// ExistenceReader reconciles control-plane rows with the driver.
type ExistenceReader interface {
	Exists(ctx context.Context, runtimeID string) (bool, error)
}

var (
	ErrPodNotFound = errors.New("pod not found")

	ErrImageNotFound = errors.New("image not found")

	ErrResourceExhausted = errors.New("host resources exhausted")

	ErrDriverUnavailable = errors.New("pod driver unavailable")

	ErrEcosystemIDRequiredForBridge = errors.New("EcosystemID is required for NetBridge")

	ErrEcosystemDisconnected = errors.New("ecosystem disconnected")

	ErrInfrastructure = errors.New("infrastructure failure")

	ErrToolUnsupported = errors.New("pod tool unsupported")
)

// ToolsOf returns Tools when p implements it. Only the Host / boot boundary
// should call this to inject Tools into the call context; workspace tools must
// not type-assert Pod themselves.
func ToolsOf(p Pod) Tools {
	if t, ok := p.(Tools); ok {
		return t
	}
	return nil
}

// TerminalsOf returns the optional terminal capability of p.
func TerminalsOf(p Pod) Terminals {
	if t, ok := p.(Terminals); ok {
		return t
	}
	return nil
}
