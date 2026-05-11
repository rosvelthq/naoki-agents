package projects

import "naokiagents/service/core/domain/naokifile"

// ResolveRuntimeInput is the resolver input.
type ResolveRuntimeInput struct {
	// ProjectID scopes the vault and per-project env lookups.
	ProjectID string

	// Image carries IMAGE.ENVS so the resolver can interpolate against it.
	Image naokifile.Image

	// Runtime is the WORKFLOWS.RUNTIME block that needs materializing.
	Runtime naokifile.Runtime

	// PerJobOverrides is the topmost interpolation scope per the spec.
	// It is supplied by the caller — typically sourced from the project_envs
	// table, but the resolver does not reach for it directly.
	PerJobOverrides map[string]string
}

// ResolvedRuntime is the resolver output. The two "gap" fields encode
// failure modes as data, not errors — the caller decides whether to fail
// the smoker, surface to the propose loop, or ignore.
type ResolvedRuntime struct {
	// EnvValues is RUNTIME.ENVS with interpolation applied.
	EnvValues map[string]string

	// SecretValues maps RUNTIME.SECRETS name → cleartext value
	// (reference resolved via the vault).
	SecretValues map[string]string

	// UnboundEnvVars lists `${VAR}` tokens encountered in the
	// interpolation pass that had no value in any visible scope and no
	// default. Stable ascending order.
	UnboundEnvVars []string

	// UnresolvedRefs lists RUNTIME.SECRETS references that the vault
	// reported missing. Stable ascending order.
	UnresolvedRefs []string
}
