package create

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	createagent "naokiagents/service/core/application/usecases/organizations/resources/agents/create"
	linkskill "naokiagents/service/core/application/usecases/organizations/resources/agents/linkskill"
	createskill "naokiagents/service/core/application/usecases/organizations/resources/skills/create"
	mcplink "naokiagents/service/core/application/usecases/projects/resources/mcpservers/link"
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
	linkMCP        *mcplink.UseCase // nil when MCP servers are not configured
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
	linkMCP *mcplink.UseCase,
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
		linkMCP:        linkMCP,
		trackers:       trackers,
		templates:      templates,
		initializeRepo: initializeRepo,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// execCreateSkill creates a skill and returns a reference to it. It keeps the
// leaf create-skill usecase dependency contained to this file so sibling files
// do not import it directly.
func (uc *UseCase) execCreateSkill(ctx context.Context, name, description, content string) (SkillRef, error) {
	resp, err := uc.createSkill.Execute(ctx, createskill.Command{
		Name:        name,
		Description: description,
		Content:     content,
	})
	if err != nil {
		return SkillRef{}, err
	}
	return SkillRef{ID: resp.Skill.ID, Name: resp.Skill.Name}, nil
}

// execLinkSkill links a skill to an agent, keeping the leaf link-skill usecase
// dependency contained to this file.
func (uc *UseCase) execLinkSkill(ctx context.Context, agentID, skillID string) error {
	_, err := uc.linkSkill.Execute(ctx, linkskill.Command{
		AgentID: agentID,
		SkillID: skillID,
	})
	return err
}
