package initialize

import (
	"regexp"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

var repoNameInvalidChars = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// sanitizeRepoName converts a human-readable name into a valid GitHub repo name:
// spaces and invalid chars become hyphens, leading/trailing hyphens are trimmed.
func sanitizeRepoName(name string) string {
	slug := repoNameInvalidChars.ReplaceAllString(name, "-")
	slug = strings.Trim(slug, "-")
	if slug == "" {
		slug = "project"
	}
	return slug
}

// UseCase validates inputs and enqueues a REPOSITORY_INITIALIZATION job.
type UseCase struct {
	projects              output.ProjectRepository
	installations         output.VCSInstallationRepository
	templates             output.TemplateRepository
	dispatch              interfaces.JobDispatchService
	hostedVCSProvider     vcs.ProviderKind
	hostedVCSInstallation string
	// Optional (WithSetups): the pending link the person sees from the click.
	setups output.VCSLinkSetupRepository
}

func NewUseCase(
	projects output.ProjectRepository,
	installations output.VCSInstallationRepository,
	templates output.TemplateRepository,
	dispatch interfaces.JobDispatchService,
	hostedVCSProvider vcs.ProviderKind,
	hostedVCSInstallation string,
) *UseCase {
	return &UseCase{
		projects:              projects,
		installations:         installations,
		templates:             templates,
		dispatch:              dispatch,
		hostedVCSProvider:     hostedVCSProvider,
		hostedVCSInstallation: hostedVCSInstallation,
	}
}

// WithSetups records each request as a vcs_link_setups row the job advances,
// so the project shows the repository as pending from the click.
func (u *UseCase) WithSetups(setups output.VCSLinkSetupRepository) *UseCase {
	u.setups = setups
	return u
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
