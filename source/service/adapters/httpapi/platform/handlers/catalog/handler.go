package catalog

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	createagent "naokiagents/service/core/application/usecases/organizations/resources/agents/create"
	deleteagent "naokiagents/service/core/application/usecases/organizations/resources/agents/delete"
	getagent "naokiagents/service/core/application/usecases/organizations/resources/agents/get"
	linkagentskill "naokiagents/service/core/application/usecases/organizations/resources/agents/linkskill"
	listagents "naokiagents/service/core/application/usecases/organizations/resources/agents/list"
	unlinkagentskill "naokiagents/service/core/application/usecases/organizations/resources/agents/unlinkskill"
	updateagent "naokiagents/service/core/application/usecases/organizations/resources/agents/update"
	createdirective "naokiagents/service/core/application/usecases/organizations/resources/directives/create"
	deletedirective "naokiagents/service/core/application/usecases/organizations/resources/directives/delete"
	getdirective "naokiagents/service/core/application/usecases/organizations/resources/directives/get"
	listdirectives "naokiagents/service/core/application/usecases/organizations/resources/directives/list"
	updatedirective "naokiagents/service/core/application/usecases/organizations/resources/directives/update"
	createskill "naokiagents/service/core/application/usecases/organizations/resources/skills/create"
	deleteskill "naokiagents/service/core/application/usecases/organizations/resources/skills/delete"
	getskill "naokiagents/service/core/application/usecases/organizations/resources/skills/get"
	listskills "naokiagents/service/core/application/usecases/organizations/resources/skills/list"
	updateskill "naokiagents/service/core/application/usecases/organizations/resources/skills/update"
)

type Handler struct {
	listAgents       *listagents.UseCase
	getAgent         *getagent.UseCase
	createAgent      *createagent.UseCase
	updateAgent      *updateagent.UseCase
	deleteAgent      *deleteagent.UseCase
	linkAgentSkill   *linkagentskill.UseCase
	unlinkAgentSkill *unlinkagentskill.UseCase

	listSkills   *listskills.UseCase
	getSkill     *getskill.UseCase
	createSkill  *createskill.UseCase
	updateSkill  *updateskill.UseCase
	deleteSkill  *deleteskill.UseCase

	listDirectives   *listdirectives.UseCase
	getDirective     *getdirective.UseCase
	createDirective  *createdirective.UseCase
	updateDirective  *updatedirective.UseCase
	deleteDirective  *deletedirective.UseCase
}

func NewHandler(
	listAgents *listagents.UseCase,
	getAgent *getagent.UseCase,
	createAgent *createagent.UseCase,
	updateAgent *updateagent.UseCase,
	deleteAgent *deleteagent.UseCase,
	linkAgentSkill *linkagentskill.UseCase,
	unlinkAgentSkill *unlinkagentskill.UseCase,
	listSkills *listskills.UseCase,
	getSkill *getskill.UseCase,
	createSkill *createskill.UseCase,
	updateSkill *updateskill.UseCase,
	deleteSkill *deleteskill.UseCase,
	listDirectives *listdirectives.UseCase,
	getDirective *getdirective.UseCase,
	createDirective *createdirective.UseCase,
	updateDirective *updatedirective.UseCase,
	deleteDirective *deletedirective.UseCase,
) *Handler {
	return &Handler{
		listAgents: listAgents, getAgent: getAgent, createAgent: createAgent,
		updateAgent: updateAgent, deleteAgent: deleteAgent,
		linkAgentSkill: linkAgentSkill, unlinkAgentSkill: unlinkAgentSkill,
		listSkills: listSkills, getSkill: getSkill, createSkill: createSkill,
		updateSkill: updateSkill, deleteSkill: deleteSkill,
		listDirectives: listDirectives, getDirective: getDirective,
		createDirective: createDirective, updateDirective: updateDirective,
		deleteDirective: deleteDirective,
	}
}

func (h *Handler) organizationID(r *http.Request) string {
	id, _ := authctx.OrganizationIDFromContext(r.Context())
	return id
}
