// Package environmentlifecycle provisions and tears down ticket-scoped environments.
package environmentlifecycle

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type EnvironmentLifecycleService struct {
	environments output.EnvironmentRepository
	envProvider  output.EnvironmentsProvider
	dispatch     interfaces.JobDispatchService
	broadcast    interfaces.BroadcastService
}

var _ interfaces.EnvironmentLifecycleService = (*EnvironmentLifecycleService)(nil)

// NewService wires the environment lifecycle. Repository and environments provider
// are required. dispatch is optional: Provision fails with an explicit error when it
// is absent. broadcast is optional: status broadcasts are skipped when it is absent.
func NewService(
	environments output.EnvironmentRepository,
	envProvider output.EnvironmentsProvider,
	dispatch interfaces.JobDispatchService,
	broadcast interfaces.BroadcastService,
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
	}
}
