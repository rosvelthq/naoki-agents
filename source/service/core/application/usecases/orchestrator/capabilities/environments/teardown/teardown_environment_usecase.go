package teardown

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type Config struct {
	TTL time.Duration
}

// UseCase performs the teardown a KindEnvironmentTeardown job was enqueued for. It runs
// on the worker, free of any inbound request deadline, which is why the provider wait
// is allowed to take minutes here and nowhere else.
type UseCase struct {
	cfg             Config
	environments    output.EnvironmentRepository
	lifecycle       interfaces.EnvironmentLifecycleService
	runtimeSettings output.OrgRuntimeSettingsRepository
}

func (u *UseCase) WithRuntimeSettings(repo output.OrgRuntimeSettingsRepository) *UseCase {
	u.runtimeSettings = repo
	return u
}

func NewUseCase(
	cfg Config,
	environments output.EnvironmentRepository,
	lifecycle interfaces.EnvironmentLifecycleService,
) *UseCase {
	if environments == nil {
		panic("teardown_environment: environment repository is required")
	}
	if lifecycle == nil {
		panic("teardown_environment: environment lifecycle service is required")
	}
	return &UseCase{cfg: cfg, environments: environments, lifecycle: lifecycle}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
