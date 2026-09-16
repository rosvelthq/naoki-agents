package process

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	runs     output.ActionRunRepository
	supabase interfaces.SupabaseIntegrationService
	links    output.VCSRepositoryLinkRepository
	vcs      output.VCSProviderRegistry
}

func NewUseCase(
	runs output.ActionRunRepository,
	supabase interfaces.SupabaseIntegrationService,
	links output.VCSRepositoryLinkRepository,
	vcs output.VCSProviderRegistry,
) *UseCase {
	if runs == nil {
		panic("process ticketactions: ActionRunRepository is required")
	}
	return &UseCase{
		runs:     runs,
		supabase: supabase,
		links:    links,
		vcs:      vcs,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
