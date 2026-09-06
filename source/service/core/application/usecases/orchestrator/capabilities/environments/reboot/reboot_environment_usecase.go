package reboot

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/core/ports/output/pod"
)

type Config struct {
	EnvironmentDomain string
	PublicBaseURL     string
	TTL               time.Duration
}

type UseCase struct {
	cfg          Config
	environments output.EnvironmentRepository
	envProvider  pod.Driver
	lifecycle    interfaces.EnvironmentLifecycleService
	broadcast    interfaces.BroadcastService
}

func NewUseCase(
	cfg Config,
	environments output.EnvironmentRepository,
	envProvider pod.Driver,
	lifecycle interfaces.EnvironmentLifecycleService,
	broadcast interfaces.BroadcastService,
) *UseCase {
	if environments == nil {
		panic("reboot_environment: environment repository is required")
	}
	if envProvider == nil {
		panic("reboot_environment: environments provider is required")
	}
	if lifecycle == nil {
		panic("reboot_environment: environment lifecycle service is required")
	}
	return &UseCase{
		cfg: cfg, environments: environments, envProvider: envProvider,
		lifecycle: lifecycle, broadcast: broadcast,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
