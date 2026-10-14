// Package ecosystem is the public API for provisioning isolated execution
// environments. It is the contract shared by the control plane, nknode and
// nkpod: before this package the protocol lived in unexported types inside
// the legacy nknode client, now deleted, with a copy in each
// binary and no versioning.
//
// The surface is the intersection of what both sides can express today. The
// in-process port (services/ecosystem/internal/pod) carries fields the wire does not —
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
	"io"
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

// Ecosystem is what every driver must implement: bring an ecosystem up, read
// it back, run something in a unit, renew its lifetime, and tear it down.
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

	// Renew resets the ecosystem's remaining lifetime. Drivers without a
	// substrate timer validate the ref and otherwise treat this as a no-op.
	Renew(ctx context.Context, ref EcosystemRef, ttl time.Duration) error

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

// OpensTerminals is the optional interactive-terminal capability. A session is
// a byte stream attached to the unit's native shell and may be resized while it
// is running. Declared as CapTerminal.
type OpensTerminals interface {
	Terminal(ctx context.Context, ref UnitRef, opts TerminalOptions) (TerminalSession, error)
}

// TerminalOptions describes the initial pseudo-terminal. Zero dimensions let
// the implementation use its defaults. WorkDir empty means the unit workspace.
type TerminalOptions struct {
	Columns uint16
	Rows    uint16
	WorkDir string
}

// TerminalSession is one attached native shell. Close must terminate the
// session and its descendants, not merely detach the caller.
type TerminalSession interface {
	io.ReadWriteCloser
	Resize(ctx context.Context, columns, rows uint16) error
}

// Reconciles answers whether an ecosystem still exists, for a caller that holds
// a stored ref and nothing else. Declared as CapExistenceCheck.
//
// It is not Inspect with the error read as an answer, and the difference is the
// reason this is a separate capability. Inspect answers from whatever the driver
// knows; a driver whose knowledge is a registry in its own process forgets
// everything when the process restarts, and a NOT_FOUND from it means "I do not
// know" rather than "it is gone". A reconciler that cannot tell those apart tears
// down live infrastructure the first time the control plane restarts.
//
// So a driver declares this only when its answer survives its own restart —
// because it asks something outside itself. A false here is a fact about the
// substrate; an error means the question could not be answered and the caller
// must do nothing.
type Reconciles interface {
	Exists(ctx context.Context, ref EcosystemRef) (bool, error)
}

// Reaches answers where one unit's port can be dialled from the process asking.
// Declared as CapDialAddress.
//
// It exists because a provisioned address is not always the address a caller has
// to dial. Both existing sides of this contract already answer exactly this
// question and answer it differently: the in-process driver prefers a published
// binding on the host and falls back to the unit's address inside its own
// isolation domain, and the node prefers publishedHost/publishedPorts and falls
// back to the unit's host. The decision between those is the driver's, because
// only the driver knows which side of the boundary the caller is on.
//
// It is one port and not the whole unit on purpose, and not Inspect, for two
// measured reasons. Inspect resolves every unit of the ecosystem, so a request
// for one unit would pay for its siblings — and worse, an in-process Inspect
// fails when any sibling reports a status it cannot map, which would let one
// broken unit take down the routing of a healthy one. The environments proxy
// runs this once per HTTP request; that is the path this shape is for.
//
// The address is host:port because that is what a caller dials and what all four
// in-process drivers already return. A driver that cannot express its units that
// way — addressable only by URL, say — declares the capability absent and the
// caller degrades out loud instead of dialling something invented.
type Reaches interface {
	DialAddress(ctx context.Context, ref UnitRef, unitPort uint16) (string, error)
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

	// Labels are opaque key/values for reconciliation and reaping, applied to
	// every unit in the ecosystem. They are what Maintains.List filters on. Needs
	// CapLabels: the remote protocol has no field for them.
	//
	// Every selector the product actually filters on is ecosystem-wide —
	// naoki.phase for the reaper, naoki.environment_id for teardown — which is why
	// they live here. A unit that needs its own adds them in Unit.Labels.
	Labels map[string]string
}

// Unit is one isolated execution unit: a microVM, a container, a function.
type Unit struct {
	// Name addresses the unit inside its ecosystem and is how a UnitRef is
	// resolved back to a spec. Stable across provisions by convention.
	Name  string
	Image string

	// Command replaces the image's entrypoint and WorkingDir is where it runs.
	// Both need CapBootCommand: the remote protocol has a field for each and
	// the node reads neither, so a driver that cannot declare this must refuse
	// rather than send them into a void.
	Command    []string
	WorkingDir string

	Env    map[string]string
	Mounts []Mount
	Ports  []Port
	Limits Limits

	// Net is the network mode. Anything but NetNone needs the matching
	// capability declared.
	Net NetMode

	// Aliases are extra in-ecosystem DNS names. Needs CapAliases.
	//
	// This is not a convenience. A workspace declares one service slug per
	// ${nki.service.<name>.port} token in its NAOKIFILE, the platform turns each
	// slug into an in-ecosystem URL (http://<slug>:<port>), and only the FIRST
	// slug becomes the unit's name. Every other slug exists only as an alias, so a
	// driver without this capability leaves those names unresolvable — measured on
	// real NAOKIFILEs: two of five declare three slugs on one unit and reference
	// all three.
	Aliases []string

	// Labels are this unit's own labels, merged over Spec.Labels, which wins
	// nothing: a key here replaces the ecosystem-wide value.
	//
	// It exists because the legacy port only ever had per-unit labels — the
	// preview path stamps naoki.repo_key and naoki.service differently on each
	// container — and dropping them would cost a human reading `docker ps` the
	// ability to tell which repo a container belongs to. No selector filters on
	// them, so this is for the reader, not the reconciler. Needs CapLabels, the
	// same as Spec.Labels: a protocol with nowhere to put a label has nowhere to
	// put this one either.
	Labels map[string]string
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

// Limits are what one unit gets. Zero means the driver's default, not zero.
//
// Every field is an integer whose unit is in its name. That is deliberate: with
// integers, "can this driver express exactly this?" has an answer, while with a
// float someone has to pick a tolerance and then defend it. It also makes a
// whole class of refusal disappear — a sub-MiB memory request cannot be written
// down, so no driver has to reject one.
//
// A driver that cannot honour a value exactly refuses it. Rounding in silence
// is how a caller ends up believing it got what it asked for: the mapping this
// replaces truncated fractional CPU, so asking for 1.5 CPUs gave you 1 and
// asking for half a CPU gave you a whole one, both without a word.
type Limits struct {
	// CPUMillis is CPU in thousandths of one CPU: 1000 is one whole CPU, 1500
	// is one and a half. It is the only limit here whose meaning genuinely
	// differs between drivers, and the difference is visible from inside the
	// unit:
	//
	//	docker   a share of CPU time (NanoCPUs = millis * 1e6). The unit still
	//	         sees every host CPU — nproc does not change. Any value exact.
	//	microvm  a count of virtual CPUs (vcpu_count = millis / 1000). nproc
	//	         returns that number, and a fraction of one cannot exist.
	//	fargate  CPU units (millis * 1024 / 1000).
	//
	// Put plainly: docker sells time, a microVM sells CPUs. So 1500 is exact in
	// one driver and unrepresentable in another. A value that is not a whole
	// multiple of 1000 needs CapFractionalCPU, and a driver without it refuses
	// rather than truncating.
	CPUMillis int

	// MemoryMiB is memory in MiB, where 1 MiB is 1024*1024 bytes — the unit the
	// machine actually allocates in. It is MiB and not MB because they differ by
	// about five percent and it compounds: 1.5 GB is 1430 MiB while 1.5 GiB is
	// 1536, and a name that says one while meaning the other is a lie a caller
	// cannot see.
	MemoryMiB int

	// DiskMiB is the unit's disk in MiB. It needs CapDiskLimit, and it is the
	// only entry here that is a floor rather than a ceiling: the remote protocol
	// grows a unit's disk to at least this much and never shrinks it below the
	// driver's own template.
	DiskMiB int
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
