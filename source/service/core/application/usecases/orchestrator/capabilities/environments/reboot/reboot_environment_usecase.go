package reboot

import (
	"context"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type Config struct {
	EnvironmentDomain string
	PublicBaseURL     string
	TTL               time.Duration
}

type appRetrier interface {
	RetryApp(ctx context.Context, environmentID string) error
}

type UseCase struct {
	cfg          Config
	environments output.EnvironmentRepository
	appRetrier   appRetrier
	lifecycle    interfaces.EnvironmentLifecycleService
	broadcast    interfaces.BroadcastService
}

func NewUseCase(
	cfg Config,
	environments output.EnvironmentRepository,
	appRetrier appRetrier,
	lifecycle interfaces.EnvironmentLifecycleService,
	broadcast interfaces.BroadcastService,
) *UseCase {
	if environments == nil {
		panic("reboot_environment: environment repository is required")
	}
	if appRetrier == nil {
		panic("reboot_environment: app retrier is required")
	}
	if lifecycle == nil {
		panic("reboot_environment: environment lifecycle service is required")
	}
	return &UseCase{
		cfg: cfg, environments: environments, appRetrier: appRetrier,
		lifecycle: lifecycle, broadcast: broadcast,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
