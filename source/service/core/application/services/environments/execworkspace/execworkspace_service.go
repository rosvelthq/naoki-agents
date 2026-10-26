// Package execworkspace resolves a repository workspace for environment execution.
package execworkspace

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type service struct {
	installations output.VCSInstallationRepository
	vcs           output.VCSProviderRegistry
	imageBuilds   output.RepoImageBuildRepository
	naokifileRes  interfaces.NaokifileResolver
	naokifilePars output.NaokifileParser
	envResolver   interfaces.ProjectsService
}

var _ interfaces.ExecWorkspaceResolver = (*service)(nil)

func NewService(
	installations output.VCSInstallationRepository,
	vcs output.VCSProviderRegistry,
	imageBuilds output.RepoImageBuildRepository,
	naokifileRes interfaces.NaokifileResolver,
	naokifilePars output.NaokifileParser,
	envResolver interfaces.ProjectsService,
) interfaces.ExecWorkspaceResolver {
	if installations == nil {
		panic("execworkspace: vcs installation repository is required")
	}
	if vcs == nil {
		panic("execworkspace: vcs provider registry is required")
	}
	if imageBuilds == nil {
		panic("execworkspace: repo image build repository is required")
	}
	if naokifileRes == nil {
		panic("execworkspace: naokifile resolver is required")
	}
	if naokifilePars == nil {
		panic("execworkspace: naokifile parser is required")
	}
	if envResolver == nil {
		panic("execworkspace: runtime env resolver is required")
	}
	return &service{installations: installations, vcs: vcs, imageBuilds: imageBuilds, naokifileRes: naokifileRes, naokifilePars: naokifilePars, envResolver: envResolver}
}
