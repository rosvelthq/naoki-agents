package composition

import (
	"fmt"

	"naokiagents/service/core/application/interfaces"
	vcsusertokensvc "naokiagents/service/core/application/services/vcsusertoken"
	listinstallations "naokiagents/service/core/application/usecases/vcs/resources/installations/list"
	createlink "naokiagents/service/core/application/usecases/vcs/resources/links/create"
	deletelink "naokiagents/service/core/application/usecases/vcs/resources/links/delete"
	evaluatelink "naokiagents/service/core/application/usecases/vcs/resources/links/evaluate"
	listrepolinks "naokiagents/service/core/application/usecases/vcs/resources/links/list"
	listbranches "naokiagents/service/core/application/usecases/vcs/resources/links/listbranches"
	updatebranch "naokiagents/service/core/application/usecases/vcs/resources/links/updatebranch"
	initializerepo "naokiagents/service/core/application/usecases/vcs/resources/repositories/initialize"
	listforinstallation "naokiagents/service/core/application/usecases/vcs/resources/repositories/listforinstallation"
	listsetups "naokiagents/service/core/application/usecases/vcs/resources/setups/list"
	retrysetup "naokiagents/service/core/application/usecases/vcs/resources/setups/retry"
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
		tokens := vcsusertokensvc.NewService(deps.VCSUserIdentity, deps.UserOAuthClient)
		AddScoped(app, func(_ di.Resolver) (*listinstallations.UseCase, error) {
			return listinstallations.NewUseCase(tokens, deps.UserOAuthClient), nil
		})
		AddScoped(app, func(_ di.Resolver) (*listforinstallation.UseCase, error) {
			return listforinstallation.NewUseCase(tokens, deps.UserOAuthClient), nil
		})
		AddScoped(app, func(r di.Resolver) (*createlink.UseCase, error) {
			return createlink.NewUseCase(
				tokens,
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
				tokens,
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
		).WithSetups(di.MustGet[output.VCSLinkSetupRepository](r)), nil
	})

	AddScoped(app, func(r di.Resolver) (*retrysetup.UseCase, error) {
		if deps.Platform.JobQueue == nil {
			return nil, fmt.Errorf("repository setup retry: job queue repository is required")
		}
		return retrysetup.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.VCSLinkSetupRepository](r),
			deps.Platform.JobQueue,
			deps.JobDispatch,
		), nil
	})

	AddScoped(app, func(r di.Resolver) (*listsetups.UseCase, error) {
		// Checked here so the boot smoke resolve fails, instead of the
		// endpoint panicking once a setup reaches the image build.
		if deps.Platform.Naokifile == nil || deps.Platform.RepoImageBuild == nil || deps.Platform.JobQueue == nil {
			return nil, fmt.Errorf("repository setups: naokifile, image build and job queue repositories are required")
		}
		return listsetups.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.VCSLinkSetupRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			deps.Platform.Naokifile,
			deps.Platform.RepoImageBuild,
			deps.Platform.JobQueue,
		), nil
	})
}
