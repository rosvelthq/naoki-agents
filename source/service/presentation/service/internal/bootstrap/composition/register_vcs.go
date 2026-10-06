package composition

import (
	"naokiagents/service/core/application/interfaces"
	listinstallations "naokiagents/service/core/application/usecases/vcs/resources/installations/list"
	createlink "naokiagents/service/core/application/usecases/vcs/resources/links/create"
	deletelink "naokiagents/service/core/application/usecases/vcs/resources/links/delete"
	evaluatelink "naokiagents/service/core/application/usecases/vcs/resources/links/evaluate"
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
	if deps.UserOAuthClient != nil {
		AddScoped(app, func(_ di.Resolver) (*listinstallations.UseCase, error) {
			return listinstallations.NewUseCase(deps.VCSUserIdentity, deps.UserOAuthClient), nil
		})
		AddScoped(app, func(_ di.Resolver) (*listforinstallation.UseCase, error) {
			return listforinstallation.NewUseCase(deps.VCSUserIdentity, deps.UserOAuthClient), nil
		})
		AddScoped(app, func(r di.Resolver) (*createlink.UseCase, error) {
			return createlink.NewUseCase(
				deps.VCSUserIdentity,
				deps.UserOAuthClient,
				deps.VCSInstallation,
				di.MustGet[output.ProjectRepository](r),
				deps.VCSRepository,
				di.MustGet[output.VCSRepositoryLinkRepository](r),
				deps.TxMgr,
				deps.JobDispatch,
				deps.Broadcast,
				di.MustGet[interfaces.EntitlementsService](r),
				deps.Platform.Naokifile,
			), nil
		})
		AddScoped(app, func(r di.Resolver) (*deletelink.UseCase, error) {
			return deletelink.NewUseCase(
				di.MustGet[output.ProjectRepository](r),
				di.MustGet[output.VCSRepositoryLinkRepository](r),
				deps.Broadcast,
			), nil
		})
		AddScoped(app, func(r di.Resolver) (*listrepolinks.UseCase, error) {
			return listrepolinks.NewUseCase(
				di.MustGet[output.ProjectRepository](r),
				di.MustGet[output.VCSRepositoryLinkRepository](r),
				deps.VCSInstallation,
				deps.Platform.Naokifile,
			), nil
		})
		AddScoped(app, func(r di.Resolver) (*listbranches.UseCase, error) {
			return listbranches.NewUseCase(
				di.MustGet[output.VCSRepositoryLinkRepository](r),
				deps.VCSRepository,
				deps.VCSUserIdentity,
				deps.UserOAuthClient,
			), nil
		})
		AddScoped(app, func(r di.Resolver) (*updatebranch.UseCase, error) {
			return updatebranch.NewUseCase(
				di.MustGet[output.ProjectRepository](r),
				di.MustGet[output.VCSRepositoryLinkRepository](r),
			), nil
		})
		AddScoped(app, func(r di.Resolver) (*evaluatelink.UseCase, error) {
			return evaluatelink.NewUseCase(
				di.MustGet[output.ProjectRepository](r),
				di.MustGet[output.VCSRepositoryLinkRepository](r),
				deps.Platform.JobQueue,
				deps.JobDispatch,
			), nil
		})
	}

	AddScoped(app, func(r di.Resolver) (*initializerepo.UseCase, error) {
		return initializerepo.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			deps.VCSInstallation,
			deps.Template,
			deps.JobDispatch,
			deps.HostedVCSProvider,
			deps.HostedVCSInstallation,
		), nil
	})
}
