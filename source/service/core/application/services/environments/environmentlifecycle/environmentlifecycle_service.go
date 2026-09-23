// Package environmentlifecycle provisions and tears down ticket-scoped environments.
package environmentlifecycle

import (
	"context"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
)

type EnvironmentLifecycleService struct {
	environments output.EnvironmentRepository
	ecosystems   ecosystems
	dispatch     interfaces.JobDispatchService
	broadcast    interfaces.BroadcastService
	repos        output.VCSRepositoryRepository
	vcs          output.VCSProviderRegistry
}

// ecosystems is what the lifecycle needs of the Ecosystems service: run a command in
// a unit, and destroy an ecosystem. Two verbs, and neither of them lists anything —
// the units of an environment are already stored as its endpoints, so asking a driver
// to discover what the database already knows was a round trip and a capability
// dependency for nothing.
type ecosystems interface {
	Exec(ctx context.Context, ref ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error)
	Destroy(ctx context.Context, ref ecosystem.EcosystemRef) error
}

var _ interfaces.EnvironmentLifecycleService = (*EnvironmentLifecycleService)(nil)

// NewService wires the environment lifecycle. Repository and environments provider
// are required. dispatch is optional: Provision fails with an explicit error when it
// is absent. broadcast is optional: status broadcasts are skipped when it is absent.
// repos+vcs are optional: when both are set, emergency persist refreshes the git
// remote URL before push so long-lived environments keep a valid install token.
func NewService(
	environments output.EnvironmentRepository,
	ecosystems ecosystems,
	dispatch interfaces.JobDispatchService,
	broadcast interfaces.BroadcastService,
	repos output.VCSRepositoryRepository,
	vcs output.VCSProviderRegistry,
) interfaces.EnvironmentLifecycleService {
	if environments == nil {
		panic("environmentlifecycle: environment repository is required")
	}
	if ecosystems == nil {
		panic("environmentlifecycle: environments provider is required")
	}
	return &EnvironmentLifecycleService{
		environments: environments,
		ecosystems:   ecosystems,
		dispatch:     dispatch,
		broadcast:    broadcast,
		repos:        repos,
		vcs:          vcs,
	}
}
