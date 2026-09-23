// Package ecosystem is the public API for provisioning isolated execution
// environments. It is the contract shared by the control plane, nknode and
// nkpod: before this package the protocol lived in unexported types inside
// source/service/adapters/environments/microvm/client.go, with a copy in each
// binary and no versioning.
//
// The surface is the intersection of what both sides can express today. The
// in-process port (core/ports/output/pod) carries fields the wire does not —
// bridge networking, aliases, host mounts, host-side port numbers — and the
// wire carries a grouping and a TTL the port does not. A driver declares what
// it actually supports (see Declaration) and answers CodeUnsupported for the
// rest, instead of silently dropping it.
//
// Nothing here performs I/O. Implementations arrive with New (in-process, step
// 05) and NewRemote (over the wire, step 02).
package ecosystem

import (
	"context"
	"time"
)

// EcosystemRef is the opaque handle to a provisioned ecosystem: the isolation
// domain and every unit in it. Its format belongs to the driver that issued
// it; callers store it and never parse it.
//
// Whether a ref names one incarnation or one name is declared, not assumed:
// see CapIncarnationRefs. It matters because callers persist refs for a long
// time, and a ref that silently rebinds to a replacement turns a stale row
// into a command executed inside somebody else's ecosystem.
type EcosystemRef string

// UnitRef is the opaque handle to one running unit. This is what the product
// persists per environment (today's ContainerRef). Same rules: never parsed,
// and CapIncarnationRefs says whether it survives a re-provision safely.
type UnitRef string

// Ecosystem is what every driver must implement. Four verbs: bring an
// ecosystem up, read it back, run something in a unit, tear it down.
//
// Consumers declare their own narrow port with just the verbs they use; Go's
// structural interfaces make any driver satisfy it without declaring so.
type Ecosystem interface {
	// Provision brings up every unit in spec, or none: a unit that fails to
	// boot fails the whole call, after the driver rolls the rest back. Units
	// cannot be added later — provision a new ecosystem instead.
	//
	// The one outcome that cannot be atomic is one nobody can observe: when
	// the call fails with CodeUnavailable the request may still have taken
	// effect, because a response can be lost after the work is done. A driver
	// that has chosen a ref before doing any I/O MUST return it even in that
	// error, so the caller can Inspect or Destroy instead of leaking. Check
	// Provisioned.Ref on every error; it is empty when there is nothing to
	// reconcile.
	Provision(ctx context.Context, spec Spec) (Provisioned, error)

	// Inspect reads current state back, for reconciling stored refs against
	// the driver. CodeNotFound means the ecosystem is gone, which is the
	// answer a reconciler acts on rather than an exception.
	Inspect(ctx context.Context, ref EcosystemRef) (Provisioned, error)

	// Exec runs a command inside one unit and waits for it.
	Exec(ctx context.Context, ref UnitRef, cmd Command) (ExecResult, error)

	// Destroy releases the ecosystem and every unit in it. It is idempotent:
	// destroying what is already gone returns nil, not CodeNotFound.
	Destroy(ctx context.Context, ref EcosystemRef) error

	// Declaration says which optional capabilities this driver honours. The
	// conformance suite reads it; so does any caller that must degrade.
	Declaration() Declaration
}

// RunsTools is the optional tool capability (nkpod's /tools/). Wire it
// explicitly at the composition root; do not type-assert at call sites.
// Declared as CapTools.
type RunsTools interface {
	RunTool(ctx context.Context, ref UnitRef, name string, args []byte) (ToolResult, error)
}

// CopiesPaths moves a path between two units. No remote driver implements it
// today. Declared as CapCopyPath.
type CopiesPaths interface {
	CopyPath(ctx context.Context, src, dst UnitRef, path string) error
}

// Maintains is discovery and cleanup by label, for the sweepers that find
// what nobody holds a ref to any more. It is optional and declared as
// CapMaintenance because a remote driver cannot enumerate a whole cloud —
// but it is not new surface: the reaper and environment teardown call exactly
// these three today.
type Maintains interface {
	// List returns every unit whose labels match all of selector.
	List(ctx context.Context, selector map[string]string) ([]Listed, error)

	// Remove tears down one unit by ref, without touching its siblings.
	// Removing what is already gone returns nil.
	Remove(ctx context.Context, ref UnitRef) error

	// PruneOrphanNets releases isolation domains with nothing left in them.
	PruneOrphanNets(ctx context.Context) error
}

// Listed is one unit a sweeper found. CreatedAt is what makes an age policy
// possible, which is the only reason sweepers list instead of guessing.
type Listed struct {
	Ref       UnitRef
	Labels    map[string]string
	CreatedAt time.Time
}

// Spec describes an ecosystem to provision.
type Spec struct {
	// Name scopes isolation (a bridge network, a namespace). Empty lets the
	// driver choose; CapBridgeNet requires a non-empty name.
	Name string

	// Units is the set to bring up together. At least one, and names must be
	// unique within the spec.
	Units []Unit

	// TTL bounds the ecosystem's life. Zero means the driver's default.
	// Honoured only when CapTTL is declared. The remote protocol carries whole
	// minutes and caps the value; a driver that cannot express the requested
	// TTL exactly answers CodeInvalid instead of rounding it.
	TTL time.Duration

	// Labels are opaque key/values for reconciliation and reaping. They are
	// what Maintains.List filters on. Needs CapLabels: the remote protocol has
	// no field for them.
	Labels map[string]string
}

// Unit is one isolated execution unit: a microVM, a container, a function.
type Unit struct {
	// Name addresses the unit inside its ecosystem and is how a UnitRef is
	// resolved back to a spec. Stable across provisions by convention.
	Name       string
	Image      string
	Command    []string
	WorkingDir string
	Env        map[string]string
	Mounts     []Mount
	Ports      []Port
	Limits     Limits

	// Net is the network mode. Anything but NetNone needs the matching
	// capability declared.
	Net NetMode

	// Aliases are extra in-ecosystem DNS names. Needs CapAliases.
	Aliases []string
}

// Mount is one path visible inside a unit.
type Mount struct {
	// HostPath is the source on the host. Needs CapHostMounts: a remote driver
	// has no host the caller can name.
	HostPath string

	// Path is where it appears inside the unit.
	Path      string
	ReadOnly  bool
	Ephemeral bool
}

// Port is a port the unit listens on.
type Port struct {
	Port uint16

	// PublishedPort asks for a specific port on the outside. Zero lets the
	// driver assign one, which is what almost every caller wants. A non-zero
	// value needs CapFixedPublishedPorts; a driver without it MUST answer
	// CodeUnsupported rather than quietly assigning a different port.
	PublishedPort uint16

	// Protocol is "tcp" when empty.
	Protocol string
}

// Limits are resource ceilings. Zero means the driver's default, not zero.
// Units are explicit here because the wire protocol left them implicit.
//
// A driver that cannot represent a value exactly MUST answer CodeInvalid and
// say so. Silently rounding is how a caller ends up believing it asked for
// something it did not get: the current remote mapping truncates fractional
// CPU and casts memory to a smaller integer, and nobody finds out.
type Limits struct {
	// CPUCores is how much CPU the unit gets, counted in cores. It is the only
	// limit here whose meaning genuinely differs between drivers, and the
	// difference is observable from inside the unit:
	//
	//	docker   a share of CPU time (NanoCPUs = cores * 1e9). The unit still
	//	         sees every host CPU — nproc does not change. Fractions exact.
	//	microvm  a count of virtual CPUs (vcpu_count). nproc returns this
	//	         number. A fraction cannot exist here.
	//	fargate  CPU units (cores * 1024), rounded up.
	//
	// So 1.5 means "one and a half cores' worth of time, on all CPUs" in one
	// driver and is unrepresentable in another. A value that is not a whole
	// number needs CapFractionalCPU; without it the driver answers
	// CodeUnsupported rather than truncating, which is how 1.5 quietly becomes
	// 1 and 0.5 quietly becomes the driver's default.
	CPUCores float64

	// MemoryBytes is exact. The remote protocol carries whole MiB.
	MemoryBytes uint64

	// DiskSizeBytes needs CapDiskLimit, and is the only entry here that is a
	// floor rather than a ceiling: the remote protocol grows the unit's disk to
	// at least this much (rootfsSizeMB, whole MiB) and never shrinks it below
	// the driver's own template.
	DiskSizeBytes uint64
}

// NetMode is how a unit reaches the network.
type NetMode string

// No mode is universal: the microvm provider refuses anything but bridge, and
// a driver declares the modes it has. Asking for an undeclared mode is
// CodeUnsupported.
const (
	// NetNone is no network. Needs CapNoNet.
	NetNone NetMode = "none"
	// NetBridge is an ecosystem-private network. Needs CapBridgeNet.
	NetBridge NetMode = "bridge"
	// NetHost shares the host's stack. Needs CapHostNet.
	NetHost NetMode = "host"
)

// Validate reports whether n is a defined mode.
func (n NetMode) Validate() error {
	switch n {
	case NetNone, NetBridge, NetHost:
		return nil
	default:
		return Errorf(CodeInvalid, "NetMode.Validate", "invalid net mode %q", string(n))
	}
}

// Provisioned is the state of an ecosystem: the handle to destroy it and one
// entry per unit.
type Provisioned struct {
	Ref    EcosystemRef
	Status Status
	Units  []ProvisionedUnit
}

// Unit returns the entry named name.
func (p Provisioned) Unit(name string) (ProvisionedUnit, bool) {
	for _, u := range p.Units {
		if u.Name == name {
			return u, true
		}
	}
	return ProvisionedUnit{}, false
}

// ProvisionedUnit is one live unit. There is no failed state here: a unit
// that did not come up fails Provision for the whole ecosystem, and its
// reason travels in the error. Today's adapter already behaves this way —
// a per-environment failure on the wire becomes a failed call, not a
// successful result holding a broken unit.
type ProvisionedUnit struct {
	Name   string
	Ref    UnitRef
	Status Status

	// Address is how to reach it. Empty when the unit declared no ports.
	Address Address
}

// Address is where a unit answers. Two hosts, because the existing protocol
// really has two: a unit reachable from inside the ecosystem at one address
// and republished to the outside at another. Collapsing them loses the only
// information that tells a caller which side it is on.
type Address struct {
	// Host is where the unit answers from inside its ecosystem.
	Host string

	// PublishedHost is where it answers from outside, when the driver
	// republishes it. Empty when it does not, and then Host is the only
	// address there is.
	PublishedHost string

	// Ports maps each declared port to what it was published as.
	Ports []PortBinding

	// Endpoint is a driver-formatted URL when the driver has one. Callers
	// prefer the hosts and ports; this is for logs and humans.
	Endpoint string
}

// PortBinding is one declared port and what it became outside the unit.
type PortBinding struct {
	// UnitPort is the port as declared in Unit.Ports — the port the process
	// inside the unit listens on.
	UnitPort uint16

	// PublishedPort is where it is reachable from PublishedHost. Needs
	// CapPublishedPorts; without it, it equals UnitPort.
	PublishedPort uint16

	Protocol string
}

// Status is the lifecycle state of an ecosystem or a unit.
type Status string

const (
	// StatusActive is running and reachable.
	StatusActive Status = "ACTIVE"
	// StatusDisconnected is gone from the driver's view without being an
	// error: released, expired, or reaped. This is what Inspect reports for
	// an ecosystem that expired on its own.
	StatusDisconnected Status = "DISCONNECTED"
)

// Command is what to run inside a unit.
type Command struct {
	// Argv is the command and its arguments. No shell is involved.
	Argv []string

	// WorkDir defaults to the unit's WorkingDir when empty.
	WorkDir string

	// Timeout bounds the call. Zero means the driver's default; the context
	// deadline still applies and wins when it is shorter. The remote protocol
	// carries whole seconds and rounds up, so a sub-second timeout is not a
	// sub-second timeout there.
	Timeout time.Duration
}

// ExecResult is the outcome of a command that ran to completion. A non-zero
// ExitCode is a result, not an error: an error means the command could not be
// run or its outcome is unknown.
type ExecResult struct {
	ExitCode int
	Stdout   string
	Stderr   string
}

// ToolResult is the outcome of a tool call.
type ToolResult struct {
	OK      bool   `json:"ok"`
	Content string `json:"content,omitempty"`
	Error   string `json:"error,omitempty"`
}

// String makes a Ref readable in logs without inviting anyone to parse it.
func (r EcosystemRef) String() string { return string(r) }

// String makes a Ref readable in logs without inviting anyone to parse it.
func (r UnitRef) String() string { return string(r) }
