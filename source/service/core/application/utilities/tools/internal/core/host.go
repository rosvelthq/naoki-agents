package core

import "naokiagents/service/core/ports/output"

// Host supplies workspace routing to workspace-bound tools.
type Host interface {
	Group() output.EnvironmentsGroup
	ResolveWorkspace(name string) (output.Environment, bool)
	WorkspaceNames() []string
}
