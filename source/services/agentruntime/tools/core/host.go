package core

import "naokiagents/services/agentruntime/tools/unit"

// Host supplies workspace routing to workspace-bound tools.
//
// It used to expose Group() pod.Ecosystem as well, which was the only reason this
// interface named the driver port at all — and it had zero callers. A tool resolves
// a workspace by name and runs things in it; nothing in the tools layer provisions,
// releases or enumerates an ecosystem, and now nothing in this interface says it
// could.
type Host interface {
	ResolveWorkspace(name string) (unit.Executor, bool)
	// WorkspaceTools returns the in-unit tool endpoint for name, or nil when that
	// unit has none. The Host is the single place allowed to answer that; call
	// sites must not type-assert.
	WorkspaceTools(name string) unit.Tools
	WorkspaceNames() []string
}
