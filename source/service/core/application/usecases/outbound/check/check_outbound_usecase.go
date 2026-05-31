package check

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/outbound"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	notifier output.OutboundNotifier
	planners map[outbound.ScopeKind]output.OutboundScopePlanner
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(notifier output.OutboundNotifier, planners map[outbound.ScopeKind]output.OutboundScopePlanner) *UseCase {
	return &UseCase{notifier: notifier, planners: planners}
}
