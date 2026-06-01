package library

import "naokiagents/service/core/domain/projectenv"

// ProjectEnvOverrides maps project env rows to per-job override values.
func ProjectEnvOverrides(envs []projectenv.Env) map[string]string {
	out := make(map[string]string, len(envs))
	for _, e := range envs {
		out[e.Name] = e.Value
	}
	return out
}
