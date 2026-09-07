package core

import "naokiagents/service/core/ports/output/pod"

// Host supplies workspace routing to workspace-bound tools.
type Host interface {
	Group() pod.Ecosystem
	ResolveWorkspace(name string) (pod.Pod, bool)
	// WorkspaceTools returns injected pod.Tools for name, or nil.
	// The Host is the single place allowed to bridge Pod → Tools.
	WorkspaceTools(name string) pod.Tools
	WorkspaceNames() []string
}

