package core

import "naokiagents/service/core/ports/output"

// Host supplies workspace routing to workspace-bound tools.
type Host interface {
	Runtime() output.ContainerRuntime
	ResolveWorkspace(name string) (containerID string, ok bool)
	WorkspaceNames() []string
}
