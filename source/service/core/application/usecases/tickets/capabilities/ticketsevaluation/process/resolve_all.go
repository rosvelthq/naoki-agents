package process

import (
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/services/agentruntime/tools/unit"
	"naokiagents/services/ecosystem"
)

// attachedWorkspace is one workspace of the session's environment as this use case
// needs it: the face it is known by, the ref it is addressed by, and something to
// run commands in.
//
// It replaces sessionworkspace.Group.Pods(), which handed out pod.Pod values with a
// Status() hardcoded to ACTIVE and a Spec() whose WorkingDir was always
// agentlooptools.WorkspacePath. Both were fictions of the adapter, so neither
// survives: the workdir is that constant directly, and nothing here reads a status.
type attachedWorkspace struct {
	name string
	ref  ecosystem.UnitRef
	exec unit.Executor
}

// resolveAll is every workspace the host can reach right now. The resolver re-reads
// on every call, so a workspace enabled earlier in the same turn is visible here.
func resolveAll(host *agentlooptools.Host, units interface {
	Unit(string) (ecosystem.UnitRef, bool)
}) map[string]attachedWorkspace {
	names := host.WorkspaceNames()
	out := make(map[string]attachedWorkspace, len(names))
	for _, name := range names {
		exec, ok := host.ResolveWorkspace(name)
		if !ok {
			continue
		}
		ref, ok := units.Unit(name)
		if !ok {
			continue
		}
		out[name] = attachedWorkspace{name: name, ref: ref, exec: exec}
	}
	return out
}
