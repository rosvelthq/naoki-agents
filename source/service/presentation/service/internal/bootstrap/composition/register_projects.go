package composition

import (
	"naokiagents/service/core/application/interfaces"
	createagent "naokiagents/service/core/application/usecases/organizations/resources/agents/create"
	linkagentskill "naokiagents/service/core/application/usecases/organizations/resources/agents/linkskill"
	createskill "naokiagents/service/core/application/usecases/organizations/resources/skills/create"
	createbacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/create"
	listactivejobs "naokiagents/service/core/application/usecases/projects/capabilities/jobs/listactive"
	mcpinspect "naokiagents/service/core/application/usecases/projects/capabilities/mcp/inspect"
	mcpoauthcomplete "naokiagents/service/core/application/usecases/projects/capabilities/mcpoauth/complete"
	mcpoauthstart "naokiagents/service/core/application/usecases/projects/capabilities/mcpoauth/start"
	mcpdelete "naokiagents/service/core/application/usecases/projects/resources/mcpservers/delete"
	mcplink "naokiagents/service/core/application/usecases/projects/resources/mcpservers/link"
	mcplist "naokiagents/service/core/application/usecases/projects/resources/mcpservers/list"
	mcpunlink "naokiagents/service/core/application/usecases/projects/resources/mcpservers/unlink"
	mcpupsert "naokiagents/service/core/application/usecases/projects/resources/mcpservers/upsert"
	addprojectmember "naokiagents/service/core/application/usecases/projects/resources/members/add"
	listprojectmembers "naokiagents/service/core/application/usecases/projects/resources/members/list"
	removeprojectmember "naokiagents/service/core/application/usecases/projects/resources/members/remove"
	updateprojectmember "naokiagents/service/core/application/usecases/projects/resources/members/update"
	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	deleteproject "naokiagents/service/core/application/usecases/projects/resources/projects/delete"
	getproject "naokiagents/service/core/application/usecases/projects/resources/projects/get"
	listprojects "naokiagents/service/core/application/usecases/projects/resources/projects/list"
	updateproject "naokiagents/service/core/application/usecases/projects/resources/projects/update"
	listprojectroles "naokiagents/service/core/application/usecases/projects/resources/roles/list"
	varsdelete "naokiagents/service/core/application/usecases/projects/resources/variables/delete"
	varslist "naokiagents/service/core/application/usecases/projects/resources/variables/list"
	varsupsert "naokiagents/service/core/application/usecases/projects/resources/variables/upsert"
	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
	initializerepo "naokiagents/service/core/application/usecases/vcs/resources/repositories/initialize"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

func registerProjectUseCases(app *App, deps RegisterDeps) {
	AddScoped(app, func(r di.Resolver) (*listprojectmembers.UseCase, error) {
		return listprojectmembers.NewUseCase(di.MustGet[output.ProjectMemberRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*addprojectmember.UseCase, error) {
		return addprojectmember.NewUseCase(
			di.MustGet[output.ProjectMemberRepository](r),
			deps.Platform.ProjectRole,
			deps.Platform.Organization,
			di.MustGet[output.ProjectRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*updateprojectmember.UseCase, error) {
		return updateprojectmember.NewUseCase(
			di.MustGet[output.ProjectMemberRepository](r),
			deps.Platform.ProjectRole,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*removeprojectmember.UseCase, error) {
		return removeprojectmember.NewUseCase(di.MustGet[output.ProjectMemberRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listprojectroles.UseCase, error) {
		return listprojectroles.NewUseCase(deps.Platform.ProjectRole), nil
	})
	AddScoped(app, func(r di.Resolver) (*createproject.UseCase, error) {
		return createproject.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[input.CurrentOrganization](r),
			di.MustGet[interfaces.EntitlementsService](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listprojects.UseCase, error) {
		return listprojects.NewUseCase(di.MustGet[output.ProjectRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*getproject.UseCase, error) {
		return getproject.NewUseCase(di.MustGet[output.ProjectRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*updateproject.UseCase, error) {
		return updateproject.NewUseCase(di.MustGet[output.ProjectRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*deleteproject.UseCase, error) {
		return deleteproject.NewUseCase(di.MustGet[output.ProjectRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listactivejobs.UseCase, error) {
		return listactivejobs.NewUseCase(
			deps.Platform.JobQueue,
			di.MustGet[output.VCSRepositoryLinkRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*varslist.UseCase, error) {
		return varslist.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			di.MustGet[output.VariableRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*varsupsert.UseCase, error) {
		args := []output.IntegrationResourceRepository{}
		if deps.SupabaseIntegrationRepository != nil {
			args = append(args, deps.SupabaseIntegrationRepository)
		}
		return varsupsert.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			di.MustGet[output.VariableRepository](r), args...,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*varsdelete.UseCase, error) {
		return varsdelete.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			di.MustGet[output.VariableRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*mcplist.UseCase, error) {
		return mcplist.NewUseCase(
			di.MustGet[output.MCPServerRepository](r),
			di.MustGet[output.MCPConnectionStore](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*mcpinspect.UseCase, error) {
		// Provider may be nil when the kill-switch is off; the use case
		// reports "unreachable" rather than dialing.
		return mcpinspect.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[interfaces.MCPServersService](r),
			deps.MCPProvider,
		), nil
	})
	if deps.MCPOAuthClient != nil && deps.MCPOAuthSigner != nil {
		AddScoped(app, func(r di.Resolver) (*mcpoauthstart.UseCase, error) {
			return mcpoauthstart.NewUseCase(
				di.MustGet[output.ProjectRepository](r),
				di.MustGet[output.MCPServerRepository](r),
				deps.MCPOAuthClient,
				di.MustGet[output.MCPConnectionStore](r),
				deps.MCPOAuthSigner,
				deps.MCPOAuthRedirectURI,
			), nil
		})
		AddScoped(app, func(r di.Resolver) (*mcpoauthcomplete.UseCase, error) {
			return mcpoauthcomplete.NewUseCase(
				di.MustGet[output.ProjectRepository](r),
				di.MustGet[output.MCPServerRepository](r),
				deps.MCPOAuthClient,
				di.MustGet[output.MCPConnectionStore](r),
				deps.MCPOAuthSigner,
				deps.MCPOAuthRedirectURI,
			), nil
		})
	}
	AddScoped(app, func(r di.Resolver) (*mcpupsert.UseCase, error) {
		uc := mcpupsert.NewUseCase(
			di.MustGet[output.MCPServerRepository](r),
			di.MustGet[input.CurrentOrganization](r),
			di.MustGet[interfaces.EntitlementsService](r),
		)
		// The discovery probe needs both ports; without OAuth wired, upsert
		// stays I/O-free.
		if deps.MCPOAuthClient != nil {
			if store, err := di.Get[output.MCPConnectionStore](r); err == nil {
				uc = uc.WithOAuthProbe(deps.MCPOAuthClient, store)
			}
		}
		return uc, nil
	})
	AddScoped(app, func(r di.Resolver) (*mcpdelete.UseCase, error) {
		return mcpdelete.NewUseCase(di.MustGet[output.MCPServerRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*mcplink.UseCase, error) {
		return mcplink.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.MCPServerRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*mcpunlink.UseCase, error) {
		return mcpunlink.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.MCPServerRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*createbacklog.UseCase, error) {
		var initializeRepo *initializerepo.UseCase
		if uc, err := di.Get[*initializerepo.UseCase](r); err == nil {
			initializeRepo = uc
		}
		return createbacklog.NewUseCase(
			di.MustGet[*createproject.UseCase](r),
			di.MustGet[*createticket.UseCase](r),
			di.MustGet[*createagent.UseCase](r),
			di.MustGet[*createskill.UseCase](r),
			di.MustGet[*linkagentskill.UseCase](r),
			di.MustGet[*mcplink.UseCase](r),
			di.MustGet[output.TicketTrackerRepository](r),
			deps.Platform.Template,
			initializeRepo,
		), nil
	})
}
