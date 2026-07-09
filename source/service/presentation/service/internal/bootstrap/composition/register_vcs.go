package composition

import (
	listinstallations "naokiagents/service/core/application/usecases/vcs/resources/installations/list"
	createlink "naokiagents/service/core/application/usecases/vcs/resources/links/create"
	deletelink "naokiagents/service/core/application/usecases/vcs/resources/links/delete"
	listrepolinks "naokiagents/service/core/application/usecases/vcs/resources/links/list"
	listbranches "naokiagents/service/core/application/usecases/vcs/resources/links/listbranches"
	updatebranch "naokiagents/service/core/application/usecases/vcs/resources/links/updatebranch"
	initializerepo "naokiagents/service/core/application/usecases/vcs/resources/repositories/initialize"
	listforinstallation "naokiagents/service/core/application/usecases/vcs/resources/repositories/listforinstallation"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

// VCSOrgRegisterDeps holds platform-scoped singletons for org-scoped VCS link and initialize use cases.
type VCSOrgRegisterDeps struct {
	RegisterDeps

	VCSUserIdentity output.VCSUserIdentityRepository
	VCSInstallation output.VCSInstallationRepository
	VCSRepository   output.VCSRepositoryRepository
	Template        output.TemplateRepository
	UserOAuthClient output.VCSUserOAuthClient

	HostedVCSProvider     vcs.ProviderKind
	HostedVCSInstallation string
}

// RegisterVCSOrgUseCases registers organization-scoped VCS repository link and initialize use cases.
func RegisterVCSOrgUseCases(app *App, deps VCSOrgRegisterDeps) {
	c := app.Container()

	if deps.UserOAuthClient != nil {
		di.Register(c, di.Scoped, func(_ *di.Scope) *listinstallations.UseCase {
			return listinstallations.NewUseCase(deps.VCSUserIdentity, deps.UserOAuthClient)
		})
		di.Register(c, di.Scoped, func(_ *di.Scope) *listforinstallation.UseCase {
			return listforinstallation.NewUseCase(deps.VCSUserIdentity, deps.UserOAuthClient)
		})
		di.Register(c, di.Scoped, func(s *di.Scope) *createlink.UseCase {
			return createlink.NewUseCase(
				deps.VCSUserIdentity,
				deps.UserOAuthClient,
				deps.VCSInstallation,
				di.Resolve[output.ProjectRepository](s),
				deps.VCSRepository,
				di.Resolve[output.VCSRepositoryLinkRepository](s),
				deps.TxMgr,
				deps.JobDispatch,
				deps.Broadcast,
			)
		})
		di.Register(c, di.Scoped, func(s *di.Scope) *deletelink.UseCase {
			return deletelink.NewUseCase(
				di.Resolve[output.ProjectRepository](s),
				di.Resolve[output.VCSRepositoryLinkRepository](s),
				deps.Broadcast,
			)
		})
		di.Register(c, di.Scoped, func(s *di.Scope) *listrepolinks.UseCase {
			return listrepolinks.NewUseCase(
				di.Resolve[output.ProjectRepository](s),
				di.Resolve[output.VCSRepositoryLinkRepository](s),
				deps.VCSInstallation,
			)
		})
		di.Register(c, di.Scoped, func(s *di.Scope) *listbranches.UseCase {
			return listbranches.NewUseCase(
				di.Resolve[output.VCSRepositoryLinkRepository](s),
				deps.VCSRepository,
				deps.VCSUserIdentity,
				deps.UserOAuthClient,
			)
		})
		di.Register(c, di.Scoped, func(s *di.Scope) *updatebranch.UseCase {
			return updatebranch.NewUseCase(
				di.Resolve[output.ProjectRepository](s),
				di.Resolve[output.VCSRepositoryLinkRepository](s),
			)
		})
	}

	di.Register(c, di.Scoped, func(s *di.Scope) *initializerepo.UseCase {
		return initializerepo.NewUseCase(
			di.Resolve[output.ProjectRepository](s),
			deps.VCSInstallation,
			deps.Template,
			deps.JobDispatch,
			deps.HostedVCSProvider,
			deps.HostedVCSInstallation,
		)
	})
}
