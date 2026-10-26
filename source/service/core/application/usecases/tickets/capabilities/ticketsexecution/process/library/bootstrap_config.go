package library

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/application/library/environments/limits"
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/services/ecosystem"
)

// ExecutionBootConfig builds the environment provider config for one execution workspace.
// ExecutionBootConfig builds one workspace's unit spec for a ticket execution.
//
// It returns a unit and not an ecosystem-scoped spec because the contract
// provisions every unit of the job in one call: the job's own name and the labels
// every unit shares belong to the caller that owns the whole set. The two labels
// that differ per workspace stay here.
//
// Command is deliberately absent. The execution image keeps itself alive — real
// NAOKIFILEs do this with IMAGE.CMD — so nothing needs a runtime keep-alive, and a
// caller that asked for one would have to check CapBootCommand first.
func ExecutionBootConfig(jobID, repoKey string, ws interfaces.ExecWorkspace) ecosystem.Unit {
	return ecosystem.Unit{
		Name:       ws.ShortName,
		Image:      ws.Build.Digest,
		WorkingDir: agentlooptools.WorkspacePath,
		Env:        environments.MergedRuntimeEnv(ws),
		Mounts: []ecosystem.Mount{{
			Path:      agentlooptools.WorkspacePath,
			Ephemeral: true,
		}},
		Limits: limits.FromNaokifile(ws.Naoki.MergedWorkflowsEnvironment()),
		Net:    ecosystem.NetBridge,
		Labels: map[string]string{
			"naoki.repo_key":  repoKey,
			"naoki.workspace": ws.ShortName,
		},
	}
}
