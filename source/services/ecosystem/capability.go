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

	// CapFractionalCPU honours a Limits.CPUCores that is not a whole number.
	// Docker does, because its number is a share of CPU time. A microVM cannot,
	// because its number is a count of virtual CPUs: 0.5 has no meaning, and
	// 1.5 truncates to 1 — a caller asking for 1.5 gets 1, and asking for 0.5
	// gets the driver's default of 1, both without being told.
	//
	// This is a capability rather than a plain CodeInvalid because it varies by
	// driver: the same spec another driver serves exactly. Granularity nobody
	// can express — sub-MiB memory, sub-minute TTL — stays CodeInvalid.
	CapFractionalCPU Capability = "fractional-cpu"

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

	// CapDiskLimit honours Limits.DiskSizeBytes. The remote protocol carries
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

	// CapCopyPath implements CopiesPaths.
	CapCopyPath Capability = "copy-path"
)

// Declaration is a driver's self-description. It travels with the driver, not
// with a config file, because the only honest source is the implementation.
type Declaration struct {
	// Driver names the implementation: "docker", "microvm", "awslambda",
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
