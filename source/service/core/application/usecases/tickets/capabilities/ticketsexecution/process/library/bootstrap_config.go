package library

import (
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/ports/output"
)

// MergedRuntimeEnv copies plain and secret env values into one map for container boot.
func MergedRuntimeEnv(ws WorkspaceEnv) map[string]string {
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
func ExecutionBootConfig(jobID, repoKey string, ws WorkspaceEnv) output.EnvironmentConfig {
	rtLim := ws.Naoki.MergedWorkflowsEnvironment().ResolvedLimits()
	return output.EnvironmentConfig{
		Image: ws.Build.Digest,
		Mounts: []output.Mount{{
			Path:      agentlooptools.WorkspacePath,
			Ephemeral: true,
		}},
		WorkingDir: agentlooptools.WorkspacePath,
		Env:        MergedRuntimeEnv(ws),
		Resources: output.ResourceLimits{
			CPUCores:    rtLim.CPUCores,
			MemoryBytes: rtLim.MemoryBytes,
		},
		NetworkMode: output.NetworkBridge,
		JobID:       jobID,
		Labels: map[string]string{
			"naoki.job_id":    jobID,
			"naoki.repo_key":  repoKey,
			"naoki.workspace": ws.ShortName,
			"naoki.phase":     "execution",
		},
	}
}
