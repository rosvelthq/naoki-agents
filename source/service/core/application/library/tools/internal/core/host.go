package core

import "naokiagents/service/core/ports/output/pod"

// Host supplies workspace routing to workspace-bound tools.
type Host interface {
	Group() pod.Ecosystem
	ResolveWorkspace(name string) (pod.Pod, bool)
	WorkspaceNames() []string
}

