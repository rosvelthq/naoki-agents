package process

import (
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/services/agentruntime/tools/unit"
)

// resolveAll is every workspace the host can reach right now, as executors.
//
// It replaces sessionworkspace.Group.Pods(), which handed out pod.Pod values whose
// Status() was hardcoded to ACTIVE. These are executors: a command can be run in
// them and nothing more, which is all this package ever did with them.
func resolveAll(host *agentlooptools.Host) map[string]unit.Executor {
	names := host.WorkspaceNames()
	out := make(map[string]unit.Executor, len(names))
	for _, name := range names {
		if env, ok := host.ResolveWorkspace(name); ok {
			out[name] = env
		}
	}
	return out
}
