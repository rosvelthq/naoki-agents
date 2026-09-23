package podbridge

import "naokiagents/services/ecosystem"

// The four declarations below say what each legacy driver honours **through
// this bridge**. That is deliberately not the same claim as "what the driver
// can do": CapPublishedPorts, for instance, is honoured only because the bridge
// reads the published port back out of Operator.ReachableAddr, and
// CapIncarnationRefs only because the bridge issues the ecosystem ref itself.
// A property of the pair belongs with the pair, which is why these live here
// and not in each driver's own package.
//
// The rule for every entry is the one the contract states: a capability that is
// declared must work. So a driver that accepts a field and drops it, rounds it,
// or answers nil without doing anything does **not** get the capability — that
// is the whole reason the list exists. Each absence below names the evidence.
//
// None of them declares CapTTL: pod.Spec has no TTL field, so New would refuse
// it. See New.

// Docker is the docker driver's declaration.
//
// Absences and why:
//
//   - no CapDiskLimit. resources.go writes Limits.DiskSizeBytes into
//     HostConfig.StorageOpt["size"], which only works on overlay2 over xfs with
//     the pquota mount option. Docker Desktop's containerd snapshotter accepts
//     the option and ignores it — measured: a container started with
//     --storage-opt size=2G reports 452G of space. Whether the limit is real
//     depends on the host, and a driver that cannot know must not promise.
//     Worse, defaults.go sets 2 GiB on every boot whether the caller asked or
//     not, so today the silence is unconditional.
//   - no CapTools. No docker Pod implements pod.Tools; only microvm's does.
//
// Declared and where it is honoured: the three net modes in network.go, aliases
// through containerConfig.NetworkAliases, Unit.Command as the container's
// Entrypoint and Unit.WorkingDir as its WorkingDir in runtime.go's Create,
// host mounts in environment_mounts.go and translateMounts, fixed published
// ports in translatePorts, labels in mergedLabels, fractional CPU as
// HostConfig.NanoCPUs (measured: --cpus 1.5 gives cpu.max "150000 100000" while
// nproc is unchanged, which is what CapFractionalCPU means — docker sells CPU
// time, not CPUs), maintenance through the Reaper, and CopyPath in copy_path.go.
var Docker = ecosystem.Declaration{
	Driver: "docker",
	Capabilities: []ecosystem.Capability{
		ecosystem.CapNoNet,
		ecosystem.CapBridgeNet,
		ecosystem.CapHostNet,
		ecosystem.CapAliases,
		ecosystem.CapBootCommand,
		ecosystem.CapHostMounts,
		ecosystem.CapPublishedPorts,
		ecosystem.CapFixedPublishedPorts,
		ecosystem.CapLabels,
		ecosystem.CapFractionalCPU,
		ecosystem.CapIncarnationRefs,
		ecosystem.CapMaintenance,
		ecosystem.CapCopyPath,
		// Measured: ContainerReachableAddr inspects the container and prefers the
		// published binding (127.0.0.1:hostPort, since the daemon binds 0.0.0.0),
		// falling back to the container's IP on the ecosystem's own network. Both
		// are addresses something is actually listening on.
		ecosystem.CapDialAddress,
		// No CapExistenceCheck, and this one is load bearing: the docker driver
		// implements no ExistenceReader, and the bridge's own record of an
		// ecosystem is a map in this process. Declaring it would make the
		// environment reconciler read every row as gone after a service restart
		// and tear down running previews. The product's behaviour today is that
		// the reconciler does not run on docker, and this keeps it that way by
		// saying so rather than by nobody having written the method.
	},
}

// MicroVM is the declaration of the legacy nknode client — the driver the
// ecosystem contract's own remote.Driver replaces. Running both against the
// same node through the same suite is how the replacement gets measured
// instead of asserted.
//
// It honours strikingly little, and every absence is a field that reaches the
// adapter and stops there:
//
//   - no CapNoNet, no CapHostNet: group.go refuses anything but bridge.
//   - no CapAliases, no CapLabels, no CapHostMounts, no CapDiskLimit: the
//     mapper never reads Aliases, Labels, Mount.HostPath or DiskSizeBytes, and
//     the wire has a field for none of the first three. DiskSizeBytes is the
//     interesting one: the wire does have rootfsSizeMB and this client never
//     used it, which is why remote.Driver can declare CapDiskLimit and this one
//     cannot.
//   - no CapFixedPublishedPorts: the node assigns host ports, and a mapping
//     with no PodPort has its HostPort repurposed as the *inside* port.
//   - no CapFractionalCPU: CPUCores becomes int(CPUCores), so 1.5 is one.
//   - no CapBootCommand: the client serialises Command and WorkingDir and the
//     node reads neither. This is the defect CapBootCommand exists to name.
//   - no CapMaintenance: List answers only when it is handed the project id it
//     should discover, and PruneOrphanNets returns nil without doing anything.
//   - no CapCopyPath: it returns ErrUnsupported.
var MicroVM = ecosystem.Declaration{
	Driver: "microvm",
	Capabilities: []ecosystem.Capability{
		ecosystem.CapBridgeNet,
		ecosystem.CapPublishedPorts,
		ecosystem.CapIncarnationRefs,
		ecosystem.CapTools,
		// One GET of the project, then publishedHost/publishedPorts for the port
		// asked about, falling back to the unit's own host. This is the same
		// derivation the contract's remote driver does from the same response.
		ecosystem.CapDialAddress,
		// Exists asks the node, so its answer outlives this process. That is the
		// property the reconciler depends on and the reason this is declared here
		// and not for docker.
		ecosystem.CapExistenceCheck,
	},
}

// AWSLambda is the Fargate-backed driver's declaration.
//
// It declares almost nothing, and for one reason worth reading: it quantises.
// CPU rounds up to the next Fargate tier — 1.5 cores becomes 1536 units and
// then 2048, which is two vCPUs — and memory rounds up to that tier's
// increment. Rounding up is still rounding, and the caller is not told, so
// CapFractionalCPU is absent. Mounts, Labels, Aliases, DiskSizeBytes and
// HostPort are not read at all and the provisioner request has no field for
// them; CopyPath returns ErrUnsupported; the pod implements no tools;
// maintenance would destroy a whole project to remove one unit.
var AWSLambda = ecosystem.Declaration{
	Driver: "awslambda",
	Capabilities: []ecosystem.Capability{
		ecosystem.CapBridgeNet,
		ecosystem.CapIncarnationRefs,
		// Derived from the Cloud Map DNS convention without a round trip, which is
		// why the driver's own test asserts it with no HTTP server at all. It is a
		// name the caller can dial inside the VPC.
		ecosystem.CapDialAddress,
		// Exists asks the provisioner API; a 404 is a fact, not a cold cache.
		ecosystem.CapExistenceCheck,
	},
}

// Mock is the in-memory driver's declaration. It accepts every field and keeps
// it in the Spec it hands back, which for a fake is what honouring means.
//
// Two absences even so, because a stub that answers nil is the fictitious
// success this contract refuses:
//
//   - no CapCopyPath: Provider.CopyPath is `return nil` and copies nothing.
//   - no CapPublishedPorts: ReachableAddr answers 127.0.0.1 on the port it was
//     asked about, so nothing is republished and there is no second number to
//     report.
//   - no CapDialAddress, for the same reason as CapBootCommand and it is worth
//     stating separately because the answer looks right. ReachableAddr formats
//     127.0.0.1 and the port it was asked about, which is a well-formed address
//     with nothing listening behind it: the mock runs no process, so Exec returns
//     a canned result and no socket is ever opened. A caller that dials what a
//     driver reports would get a refused connection, which is exactly the
//     fictitious success the declaration exists to prevent.
//   - no CapBootCommand. This one was declared first and the conformance suite
//     took it away, which is worth keeping in the comment. The mock accepts
//     Unit.Command and keeps it in the Spec it hands back, and that looked like
//     honouring it. Then CapBootCommand got a functional scenario — boot a unit
//     whose Command leaves a mark, then read the mark back — and the mock had
//     nothing to show, because recording a command is not running one. A fake
//     may stand in for a substrate; it may not claim an effect it cannot have.
//
// CapMaintenance is declared: List and Remove act on the in-memory runtime, and
// PruneOrphanNets returning nil is the truth when there are no networks.
var Mock = ecosystem.Declaration{
	Driver: "mock",
	Capabilities: []ecosystem.Capability{
		ecosystem.CapNoNet,
		ecosystem.CapBridgeNet,
		ecosystem.CapHostNet,
		ecosystem.CapAliases,
		ecosystem.CapHostMounts,
		ecosystem.CapFixedPublishedPorts,
		ecosystem.CapLabels,
		ecosystem.CapFractionalCPU,
		ecosystem.CapDiskLimit,
		ecosystem.CapIncarnationRefs,
		ecosystem.CapMaintenance,
	},
}
