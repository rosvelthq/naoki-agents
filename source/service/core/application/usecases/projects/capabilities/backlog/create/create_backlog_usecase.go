package create

import (
	"naokiagents/service/core/application/interfaces"
	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
	initializerepo "naokiagents/service/core/application/usecases/vcs/resources/repositories/initialize"
	"naokiagents/service/core/ports/output"
)

// UseCase creates a project and populates it with tickets from a generated backlog.
// Each BacklogTask becomes a TO_DO ticket assigned to Naoki.
// When initializeRepo is configured, the product type is automatically mapped to a
// template package and a private hosted repo is initialized — tickets auto-start
// once the repo link is established.
type UseCase struct {
	createProject  *createproject.UseCase
	createTicket   *createticket.UseCase
	trackers       output.TicketTrackerRepository
	templates      output.TemplateRepository
	initializeRepo *initializerepo.UseCase // nil when hosted VCS is not configured
}

func NewUseCase(
	createProject *createproject.UseCase,
	createTicket *createticket.UseCase,
	trackers output.TicketTrackerRepository,
	templates output.TemplateRepository,
	initializeRepo *initializerepo.UseCase,
) *UseCase {
	return &UseCase{
		createProject:  createProject,
		createTicket:   createTicket,
		trackers:       trackers,
		templates:      templates,
		initializeRepo: initializeRepo,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
