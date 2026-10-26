package composition

import (
	orgagentrepo "naokiagents/service/adapters/repositories/orgagentrepository/postgresql"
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
	listorgdirectives "naokiagents/service/core/application/usecases/organizations/resources/directives/list"
	updatedirective "naokiagents/service/core/application/usecases/organizations/resources/directives/update"
	createskill "naokiagents/service/core/application/usecases/organizations/resources/skills/create"
	deleteskill "naokiagents/service/core/application/usecases/organizations/resources/skills/delete"
	getskill "naokiagents/service/core/application/usecases/organizations/resources/skills/get"
	listskills "naokiagents/service/core/application/usecases/organizations/resources/skills/list"
	updateskill "naokiagents/service/core/application/usecases/organizations/resources/skills/update"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

func registerCatalogUseCases(app *App, deps RegisterDeps) {
	// The agent avatar pointer is a plain DB accessor (org_agents.avatar_object_id)
	// with no storage dependency, so it is registered here (always) rather than in
	// the storage-gated block: the agents list embeds signed avatar URLs (D-27)
	// only when ObjectStorage is present, but must resolve the pointer regardless.
	AddScoped(app, func(r di.Resolver) (output.AgentAvatarPointer, error) {
		return orgagentrepo.NewRepository(deps.PG, di.MustGet[input.CurrentOrganization](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listagents.UseCase, error) {
		return listagents.NewUseCase(
			di.MustGet[output.OrgAgentRepository](r),
			di.MustGet[output.AgentAvatarPointer](r),
			imagesOrNoop(deps.ObjectStorage),
			di.MustGet[input.CurrentOrganization](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*getagent.UseCase, error) {
		return getagent.NewUseCase(di.MustGet[output.OrgAgentRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*createagent.UseCase, error) {
		return createagent.NewUseCase(di.MustGet[output.OrgAgentRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*updateagent.UseCase, error) {
		return updateagent.NewUseCase(di.MustGet[output.OrgAgentRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*deleteagent.UseCase, error) {
		return deleteagent.NewUseCase(di.MustGet[output.OrgAgentRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*linkagentskill.UseCase, error) {
		return linkagentskill.NewUseCase(
			di.MustGet[output.OrgAgentRepository](r),
			di.MustGet[output.OrgSkillRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*unlinkagentskill.UseCase, error) {
		return unlinkagentskill.NewUseCase(di.MustGet[output.OrgAgentRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listskills.UseCase, error) {
		return listskills.NewUseCase(di.MustGet[output.OrgSkillRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*getskill.UseCase, error) {
		return getskill.NewUseCase(di.MustGet[output.OrgSkillRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*createskill.UseCase, error) {
		return createskill.NewUseCase(di.MustGet[output.OrgSkillRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*updateskill.UseCase, error) {
		return updateskill.NewUseCase(di.MustGet[output.OrgSkillRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*deleteskill.UseCase, error) {
		return deleteskill.NewUseCase(di.MustGet[output.OrgSkillRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listorgdirectives.UseCase, error) {
		return listorgdirectives.NewUseCase(di.MustGet[output.OrgDirectiveRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*getdirective.UseCase, error) {
		return getdirective.NewUseCase(di.MustGet[output.OrgDirectiveRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*createdirective.UseCase, error) {
		return createdirective.NewUseCase(di.MustGet[output.OrgDirectiveRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*updatedirective.UseCase, error) {
		return updatedirective.NewUseCase(di.MustGet[output.OrgDirectiveRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*deletedirective.UseCase, error) {
		return deletedirective.NewUseCase(di.MustGet[output.OrgDirectiveRepository](r)), nil
	})
}
