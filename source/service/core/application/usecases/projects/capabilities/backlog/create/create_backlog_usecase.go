package create

import (
	"naokiagents/service/core/application/interfaces"
	createagent "naokiagents/service/core/application/usecases/organizations/resources/agents/create"
	linkskill "naokiagents/service/core/application/usecases/organizations/resources/agents/linkskill"
	createskill "naokiagents/service/core/application/usecases/organizations/resources/skills/create"
	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
	initializerepo "naokiagents/service/core/application/usecases/vcs/resources/repositories/initialize"
	"naokiagents/service/core/ports/output"
)

// When initializeRepo is configured, the product type is automatically mapped to a
// once the repo link is established.
type UseCase struct {
	createProject  *createproject.UseCase
	createTicket   *createticket.UseCase
	createAgent    *createagent.UseCase
	createSkill    *createskill.UseCase
	linkSkill      *linkskill.UseCase
	trackers       output.TicketTrackerRepository
	templates      output.TemplateRepository
	initializeRepo *initializerepo.UseCase // nil when hosted VCS is not configured
}

func NewUseCase(
	createProject *createproject.UseCase,
	createTicket *createticket.UseCase,
	createAgent *createagent.UseCase,
	createSkill *createskill.UseCase,
	linkSkill *linkskill.UseCase,
	trackers output.TicketTrackerRepository,
	templates output.TemplateRepository,
	initializeRepo *initializerepo.UseCase,
) *UseCase {
	return &UseCase{
		createProject:  createProject,
		createTicket:   createTicket,
		createAgent:    createAgent,
		createSkill:    createSkill,
		linkSkill:      linkSkill,
		trackers:       trackers,
		templates:      templates,
		initializeRepo: initializeRepo,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
