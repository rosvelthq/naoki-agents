package projects

import (
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/variable"
)

// ResolveRuntimeInput is the resolver input.
type ResolveRuntimeInput struct {
	ProjectID string

	// RepositoryID scopes configured variables. Empty skips store inject
	// (interpolation still runs on WorkflowsEnv / overrides).
	RepositoryID string

	// ValueTarget selects which bindings apply. Empty → development.
	ValueTarget variable.ValueTarget

	// TicketID, when set, applies ticket overlays on resolve.
	TicketID string

	// ImageEnv is the merged $root + IMAGE ENVIRONMENT (interpolation scope).
	ImageEnv naokifile.Environment

	// WorkflowsEnv is the merged $root + WORKFLOWS ENVIRONMENT.
	WorkflowsEnv naokifile.Environment

	// IntegrationTemplates are the WORKFLOWS RUN/SET bodies whose explicit
	// int.* references must be materialized as canonical INT__* environment vars.
	IntegrationTemplates []string

	// PerJobOverrides is the topmost interpolation scope per the spec.
	PerJobOverrides map[string]string
}

// ResolvedRuntime is the resolver output.
type ResolvedRuntime struct {
	EnvValues           map[string]string
	SecretValues        map[string]string
	UnboundEnvVars      []string
	UnresolvedRefs      []string
	IntegrationWarnings []IntegrationWarning
}

type IntegrationWarning struct {
	Reference string
	Code      string
}
