// Package environmentlifecycle provisions and tears down ticket-scoped environments.
package environmentlifecycle

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/core/ports/output/pod"
)

type EnvironmentLifecycleService struct {
	environments output.EnvironmentRepository
	envProvider  pod.Driver
	dispatch     interfaces.JobDispatchService
	broadcast    interfaces.BroadcastService
	repos        output.VCSRepositoryRepository
	vcs          output.VCSProviderRegistry
}

var _ interfaces.EnvironmentLifecycleService = (*EnvironmentLifecycleService)(nil)

// NewService wires the environment lifecycle. Repository and environments provider
// are required. dispatch is optional: Provision fails with an explicit error when it
// is absent. broadcast is optional: status broadcasts are skipped when it is absent.
// repos+vcs are optional: when both are set, emergency persist refreshes the git
// remote URL before push so long-lived environments keep a valid install token.
func NewService(
	environments output.EnvironmentRepository,
	envProvider pod.Driver,
	dispatch interfaces.JobDispatchService,
	broadcast interfaces.BroadcastService,
	repos output.VCSRepositoryRepository,
	vcs output.VCSProviderRegistry,
) interfaces.EnvironmentLifecycleService {
	if environments == nil {
		panic("environmentlifecycle: environment repository is required")
	}
	if envProvider == nil {
		panic("environmentlifecycle: environments provider is required")
	}
	return &EnvironmentLifecycleService{
		environments: environments,
		envProvider:  envProvider,
		dispatch:     dispatch,
		broadcast:    broadcast,
		repos:        repos,
		vcs:          vcs,
	}
}
