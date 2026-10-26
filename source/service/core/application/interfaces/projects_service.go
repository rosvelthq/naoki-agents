package interfaces

import (
	"context"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/variable"
)

// ProjectsService is the projects module contract.
type ProjectsService interface {
	// AggregateDeclared returns the declared-vs-configured env view
	// across every repo linked to the project. When ticketID is non-empty,
	// contract files are also read from that ticket's exec branch and unioned.
	AggregateDeclared(ctx context.Context, orgID, projectID, ticketID string) (*DeclaredView, error)

	// ResolveRuntime materializes WORKFLOWS.ENVIRONMENT.VARIABLES and
	// configured project variables into concrete values for one execution.
	ResolveRuntime(ctx context.Context, in ResolveRuntimeInput) (*ResolvedRuntime, error)
}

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

// EnvRequirement is one runtime env declared by at least one linked repo
// (NAOKIFILE WORKFLOWS.ENVIRONMENT.VARIABLES and/or dotenv-family contracts
// discovered anywhere under the linked repo tree).
// Default carries the raw declared value when known (interpolation syntax
// allowed); empty when the key came only from a dotenv contract. DeclaredBy
// lists the repository ids that declare it, in stable lexicographic order.
type EnvRequirement struct {
	Name       string
	Default    string
	DeclaredBy []string
}

// DeclaredView is the aggregated declared-vs-configured view.
//
//   - Envs lists keys declared across linked repos.
//   - ConfiguredEnvs are names from wsp_variables across linked repos.
//   - ConfiguredSecrets are the sensitive subset of configured names.
//   - MissingEnvs are declared names lacking a configured row in at least
//     one declaring repo.
type DeclaredView struct {
	Envs []EnvRequirement

	ConfiguredEnvs    []string
	ConfiguredSecrets []string

	MissingEnvs []string
}
