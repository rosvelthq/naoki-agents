package mock

import ecosystemcontract "naokiagents/services/ecosystem"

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
var declaration = ecosystemcontract.Declaration{
	Driver: "mock",
	Capabilities: []ecosystemcontract.Capability{
		ecosystemcontract.CapNoNet,
		ecosystemcontract.CapBridgeNet,
		ecosystemcontract.CapHostNet,
		ecosystemcontract.CapAliases,
		ecosystemcontract.CapHostMounts,
		ecosystemcontract.CapFixedPublishedPorts,
		ecosystemcontract.CapLabels,
		ecosystemcontract.CapFractionalCPU,
		ecosystemcontract.CapDiskLimit,
		ecosystemcontract.CapMaintenance,
		ecosystemcontract.CapTerminal,
	},
}
