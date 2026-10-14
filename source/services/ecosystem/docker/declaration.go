package docker

import "naokiagents/services/ecosystem"

// Docker is the docker driver's declaration.
//
// Absences and why:
//
//   - no CapDiskLimit. --storage-opt size= only works on overlay2 over xfs with
//     the pquota mount option. Docker Desktop's containerd snapshotter accepts
//     the option and ignores it — measured: a container started with
//     --storage-opt size=2G reports 452G of space. GHA runners refuse the
//     create outright. A driver that cannot know must not promise, so
//     setResourceLimits does not write StorageOpt at all; DiskSizeBytes on the
//     Spec stays a no-op here (defaults.go may still fill the field for the
//     in-process record).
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
var declaration = ecosystem.Declaration{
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
		ecosystem.CapMaintenance,
		ecosystem.CapCopyPath,
		ecosystem.CapTerminal,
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
