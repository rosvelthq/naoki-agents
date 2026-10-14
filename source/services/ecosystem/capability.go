package ecosystem

// A Capability is one thing a driver may or may not be able to do. The list is
// not a wish list: every entry here is a field or an operation that exists on
// one side of the contract and not the other, which is exactly why a caller
// cannot assume it.
//
// A driver declares what it honours. Anything it does not declare and is asked
// for must fail with CodeUnsupported — never be dropped silently, which is the
// failure mode this whole package exists to remove.
type Capability string

const (
	// CapNoNet honours NetNone. Not every driver does: the microvm provider
	// refuses anything but bridge.
	CapNoNet Capability = "no-net"

	// CapFractionalCPU honours a Limits.CPUMillis that is not a whole multiple
	// of 1000. Docker does, because its number is a share of CPU time. A microVM
	// cannot, because its number is a count of virtual CPUs: 500 millis has no
	// meaning there, and 1500 truncates to one — a caller asking for one and a
	// half CPUs gets one, and a caller asking for half gets a whole one, both
	// without being told.
	//
	// This is a capability rather than a plain CodeInvalid because it varies by
	// driver: the same spec another driver serves exactly. Granularity nobody
	// can express — sub-MiB memory, sub-minute TTL — stays CodeInvalid.
	CapFractionalCPU Capability = "fractional-cpu"

	// CapBootCommand honours Unit.Command and Unit.WorkingDir: what the unit
	// runs instead of its image's entrypoint, and where it runs it.
	//
	// The two travel together because no driver on either side honours one
	// without the other. Docker honours both. The remote protocol carries both
	// fields — WireUnitSpec has command and workingDir — and nknode reads
	// neither: source/metalnode's boot path touches env.Name, env.Image,
	// env.Ports, env.CPU, env.Memory, env.Env, env.Mounts and
	// env.RootfsSizeMB, and nothing else. A caller that sets Unit.Command
	// against that node gets the image's own entrypoint and no word about it.
	//
	// A real caller asks for it today: boot_config.go in
	// core/application/library/environments sets Command to a keep-alive shell
	// on every environment it boots. Docker runs that. The microVM path drops
	// it and says nothing, which is the only claim made here — what the dropped
	// command does or does not cause downstream is not diagnosed, and an earlier
	// draft of this comment overstated it. This capability turns the silence
	// into a refusal; making the node honour the field is a separate decision.
	CapBootCommand Capability = "boot-command"

	// CapTTL honours Spec.TTL. The wire protocol has ttlMinutes; the
	// in-process driver has no expiry of its own.
	CapTTL Capability = "ttl"

	// CapBridgeNet honours NetBridge: an ecosystem-private network.
	CapBridgeNet Capability = "bridge-net"

	// CapHostNet honours NetHost.
	CapHostNet Capability = "host-net"

	// CapAliases honours Unit.Aliases.
	CapAliases Capability = "aliases"

	// CapHostMounts honours Mount.HostPath. A remote driver has no host the
	// caller can name, so it mounts ephemeral paths only.
	CapHostMounts Capability = "host-mounts"

	// CapPublishedPorts reports PortBinding.PublishedPort distinct from
	// UnitPort. Without it, published equals declared.
	CapPublishedPorts Capability = "published-ports"

	// CapFixedPublishedPorts honours a non-zero Port.PublishedPort: the caller
	// choosing the outside port instead of taking what it is given. Docker
	// does this today; a remote driver assigns its own.
	CapFixedPublishedPorts Capability = "fixed-published-ports"

	// CapLabels honours Spec.Labels, and is what makes Maintains.List
	// meaningful. The remote protocol has no field for labels.
	CapLabels Capability = "labels"

	// CapDiskLimit honours Limits.DiskMiB. The remote protocol carries
	// it as rootfsSizeMB — a field nknode has had since image builds needed
	// room for docker layers, and which the control plane's own client never
	// declared, so until now no caller could ask for it.
	CapDiskLimit Capability = "disk-limit"

	// CapIncarnationRefs guarantees that a ref names one incarnation: after an
	// ecosystem is destroyed and provisioned again under the same Spec.Name,
	// the old refs answer CodeNotFound instead of reaching the replacement.
	//
	// The remote driver cannot declare it. Its refs are the project id and the
	// unit name, both stable coordinates, and the protocol offers nothing to
	// mix in: the only other identifier in a response is namespace, which is
	// derived from the id. A caller that persists a ref across a re-provision
	// and needs to be sure must check against a driver that declares this.
	CapIncarnationRefs Capability = "incarnation-refs"

	// CapMaintenance implements Maintains: discovery by label, targeted
	// removal, orphan-network pruning.
	CapMaintenance Capability = "maintenance"

	// CapTools implements RunsTools.
	CapTools Capability = "tools"

	// CapTerminal implements OpensTerminals.
	CapTerminal Capability = "terminal"

	// CapCopyPath implements CopiesPaths.
	CapCopyPath Capability = "copy-path"

	// CapExistenceCheck implements Reconciles: whether a stored ref still names
	// something, answered from outside this process.
	//
	// The two drivers that implement the legacy ExistenceReader are the two whose
	// state lives in a node or a cloud API; the two that do not are the ones whose
	// state is a map in memory. That split is already the product's behaviour —
	// the environment reconciler simply does not run on docker — and this makes it
	// a declaration instead of a type assertion.
	CapExistenceCheck Capability = "existence-check"

	// CapDialAddress implements Reaches: where one unit's port answers right
	// now, from the process that asks.
	//
	// Every driver that exists declares it — the four in-process ones all
	// implement ReachableAddr, and the node's environment response carries the
	// host and published ports a remote driver derives it from. It is still
	// optional rather than a method on Ecosystem, because "dial this" is not a
	// property every future driver can have: one that publishes units only
	// behind a URL or a load balancer has no host:port to give, and a caller
	// that needs one has to find that out rather than dial something invented.
	CapDialAddress Capability = "dial-address"
)

// Declaration is a driver's self-description. It travels with the driver, not
// with a config file, because the only honest source is the implementation.
type Declaration struct {
	// Driver names the implementation: "docker", "microvm", "remote",
	// "remote", "mock". Nothing on either existing side carries this; it is
	// here because the conformance suite (step 03) has to say which driver
	// failed a shared test, and a declaration that cannot name itself makes a
	// useless failure message. It is local — it does not cross the wire.
	Driver string

	// Capabilities is what this driver honours. Order is not significant.
	Capabilities []Capability
}

// Supports reports whether c is declared.
func (d Declaration) Supports(c Capability) bool {
	for _, have := range d.Capabilities {
		if have == c {
			return true
		}
	}
	return false
}

// Require returns a CodeUnsupported error naming op when c is not declared,
// and nil when it is. Drivers use it to answer the same way for every
// capability they lack.
func (d Declaration) Require(c Capability, op string) error {
	if d.Supports(c) {
		return nil
	}
	return Errorf(CodeUnsupported, op, "driver %q does not support %q", d.Driver, string(c))
}
