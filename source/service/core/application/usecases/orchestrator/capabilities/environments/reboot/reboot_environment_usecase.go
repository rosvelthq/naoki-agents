package reboot

import (
	"context"
	"naokiagents/services/ecosystem"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type Config struct {
	EnvironmentDomain string
	PublicBaseURL     string
	TTL               time.Duration
}

// ecosystems is what rebooting needs of the Ecosystems service: run a command in a
// unit. One verb — a reboot pulls and touches inside units that already exist, and
// the units come from the environment's stored endpoints rather than from a
// label listing the remote protocol cannot serve.
type ecosystems interface {
	Exec(ctx context.Context, ref ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error)
}

type UseCase struct {
	cfg          Config
	environments output.EnvironmentRepository
	ecosystems   ecosystems
	lifecycle    interfaces.EnvironmentLifecycleService
	broadcast    interfaces.BroadcastService
}

func NewUseCase(
	cfg Config,
	environments output.EnvironmentRepository,
	ecosystems ecosystems,
	lifecycle interfaces.EnvironmentLifecycleService,
	broadcast interfaces.BroadcastService,
) *UseCase {
	if environments == nil {
		panic("reboot_environment: environment repository is required")
	}
	if ecosystems == nil {
		panic("reboot_environment: environments provider is required")
	}
	if lifecycle == nil {
		panic("reboot_environment: environment lifecycle service is required")
	}
	return &UseCase{
		cfg: cfg, environments: environments, ecosystems: ecosystems,
		lifecycle: lifecycle, broadcast: broadcast,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
