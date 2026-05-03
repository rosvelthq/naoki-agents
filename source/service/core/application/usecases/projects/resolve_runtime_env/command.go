// Package resolve_runtime_env materializes the NAOKIFILE
// `WORKFLOWS.RUNTIME` contract for a single project: it walks the spec's
// interpolation order, evaluates `${VAR}` / `${VAR:-default}` against the
// visible scopes, resolves `RUNTIME.SECRETS` references via the vault,
// and reports unresolved-secret / unbound-variable gaps as typed data.
//
// The resolver is the only place that knows the spec's resolution order
// for the SCRIPTS scope (per-job overrides → RUNTIME.ENVS → IMAGE.ENVS →
// resolved RUNTIME.SECRETS). The smoker (step 16) and the future
// execution worker both call into this usecase before invoking the
// runtime adapter.
//
// Spec: .context/plan/IP-184/17-env-and-secrets.md
package resolve_runtime_env

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
)

// Command is the resolver input.
type Command struct {
	interfaces.UseCaseBaseCommand

	// ProjectID scopes the vault and per-project env lookups.
	ProjectID string

	// Image carries IMAGE.ENVS so the resolver can interpolate against
	// it (scope 3 for SCRIPTS).
	Image naokifile.Image

	// Runtime is the WORKFLOWS.RUNTIME block that needs materializing.
	Runtime naokifile.Runtime

	// PerJobOverrides is the topmost interpolation scope per the spec.
	// It is supplied by the caller (smoker / execution worker / propose
	// loop) — typically sourced from the project_envs table, but the
	// resolver does not reach for it directly. Keeping this caller-
	// supplied keeps the resolver pure and trivially testable.
	PerJobOverrides map[string]string
}

// Response is the resolver output. The two "gap" fields encode failure
// modes as data, not errors — the caller decides whether to fail the
// smoker, surface to the propose loop, or ignore.
type Response struct {
	interfaces.UseCaseBaseResult

	// EnvValues is RUNTIME.ENVS with interpolation applied. Keys match
	// the source map. Includes per-job override entries that did not
	// shadow a RUNTIME.ENVS key — the caller injects this whole map
	// into the job process.
	EnvValues map[string]string

	// SecretValues maps RUNTIME.SECRETS name → cleartext value
	// (reference resolved via the vault). Empty when every reference
	// is missing.
	SecretValues map[string]string

	// UnboundEnvVars lists `${VAR}` tokens encountered in the
	// interpolation pass that had no value in any visible scope and no
	// default. Empty when every token resolves. Stable ascending order.
	UnboundEnvVars []string

	// UnresolvedRefs lists RUNTIME.SECRETS references that the vault
	// reported missing. Stable ascending order.
	UnresolvedRefs []string
}
