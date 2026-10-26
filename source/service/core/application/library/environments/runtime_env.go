package environments

import "naokiagents/service/core/application/interfaces"

// MergedRuntimeEnv copies plain and secret env values into one map for container boot.
func MergedRuntimeEnv(ws interfaces.ExecWorkspace) map[string]string {
	envVars := make(map[string]string, len(ws.Env.EnvValues)+len(ws.Env.SecretValues))
	for k, v := range ws.Env.EnvValues {
		envVars[k] = v
	}
	for k, v := range ws.Env.SecretValues {
		envVars[k] = v
	}
	return envVars
}
