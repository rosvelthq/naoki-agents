package promote

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	revisions     output.NaokifileRevisionRepository
	heads         output.NaokifileHeadRepository
	evaluations   output.NaokifileEvaluationRepository
	promotions    output.NaokifilePromotionRepository
	repos         output.VCSRepositoryRepository
	links         output.VCSRepositoryLinkRepository
	installations output.VCSInstallationRepository
	vcs           output.VCSProviderRegistry
	imageBuilds   output.RepoImageBuildRepository
	envProvider   output.EnvironmentsProvider
	parser        output.NaokifileParser
	// trackers and reviewTickets are optional: nil leaves Publish opening the
	// pull request only, with no review ticket. Both must be set to enable it.
	trackers      output.TicketTrackerRepository
	reviewTickets ReviewTicketCreator
}

func NewUseCase(
	revisions output.NaokifileRevisionRepository,
	heads output.NaokifileHeadRepository,
	evaluations output.NaokifileEvaluationRepository,
	promotions output.NaokifilePromotionRepository,
	repos output.VCSRepositoryRepository,
	links output.VCSRepositoryLinkRepository,
	installations output.VCSInstallationRepository,
	vcs output.VCSProviderRegistry,
	imageBuilds output.RepoImageBuildRepository,
	envProvider output.EnvironmentsProvider,
	parser output.NaokifileParser,
	trackers output.TicketTrackerRepository,
	reviewTickets ReviewTicketCreator,
) *UseCase {
	if revisions == nil || heads == nil || evaluations == nil || promotions == nil || repos == nil || links == nil || installations == nil || vcs == nil || parser == nil {
		panic("promote naokifile: required dependency is nil")
	}
	return &UseCase{
		revisions:     revisions,
		heads:         heads,
		evaluations:   evaluations,
		promotions:    promotions,
		repos:         repos,
		links:         links,
		installations: installations,
		vcs:           vcs,
		imageBuilds:   imageBuilds,
		envProvider:   envProvider,
		parser:        parser,
		trackers:      trackers,
		reviewTickets: reviewTickets,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
