package projects

import "naokiagents/service/core/domain/naokifile"

// ResolveRuntimeInput is the resolver input.
type ResolveRuntimeInput struct {
	ProjectID string

	// ImageEnv is the merged $root + IMAGE ENVIRONMENT (interpolation scope).
	ImageEnv naokifile.Environment

	// WorkflowsEnv is the merged $root + WORKFLOWS ENVIRONMENT.
	WorkflowsEnv naokifile.Environment

	// SecretRefs maps secret name → vault reference. Sourced from the project
	// runtime store, not from NAOKIFILE (v2 removed inline secret declarations).
	SecretRefs map[string]string

	// PerJobOverrides is the topmost interpolation scope per the spec.
	PerJobOverrides map[string]string
}

// ResolvedRuntime is the resolver output.
type ResolvedRuntime struct {
	EnvValues      map[string]string
	SecretValues   map[string]string
	UnboundEnvVars []string
	UnresolvedRefs []string
}
