package library

import (
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/ports/output/pod"
)

// MergedRuntimeEnv copies plain and secret env values into one map for container boot.
func MergedRuntimeEnv(ws Workspace) map[string]string {
	envVars := make(map[string]string, len(ws.Env.EnvValues)+len(ws.Env.SecretValues))
	for k, v := range ws.Env.EnvValues {
		envVars[k] = v
	}
	for k, v := range ws.Env.SecretValues {
		envVars[k] = v
	}
	return envVars
}

// ExecutionBootConfig builds the environment provider config for one execution workspace.
func ExecutionBootConfig(jobID, repoKey string, ws Workspace) pod.Spec {
	rtLim := ws.Naoki.MergedWorkflowsEnvironment().ResolvedLimits()
	return pod.Spec{
		Image: ws.Build.Digest,
		Mounts: []pod.Mount{{
			Path:      agentlooptools.WorkspacePath,
			Ephemeral: true,
		}},
		WorkingDir: agentlooptools.WorkspacePath,
		Variables:        MergedRuntimeEnv(ws),
		Resources: pod.Limits{
			CPUCores:    rtLim.CPUCores,
			MemoryBytes: rtLim.MemoryBytes,
		},
		NetMode: pod.NetBridge,
		EcosystemID: pod.EcosystemID(jobID),
		Labels: map[string]string{
			"naoki.job_id":    jobID,
			"naoki.repo_key":  repoKey,
			"naoki.workspace": ws.ShortName,
			"naoki.phase":     "execution",
		},
	}
}
