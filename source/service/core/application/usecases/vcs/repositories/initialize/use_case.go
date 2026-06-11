package initialize

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"naokiagents/service/core/application/interfaces"
	repoinitenqueue "naokiagents/service/core/application/library/jobenqueue/repositoryinitialization"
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

// Execute validates the command and enqueues a REPOSITORY_INITIALIZATION job.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.UserID == "" || cmd.OrganizationID == "" || cmd.ProjectID == "" {
		return Response{}, fmt.Errorf("user, organization and project are required")
	}
	if cmd.TemplateID == "" || cmd.Name == "" {
		return Response{}, fmt.Errorf("template_id and name are required")
	}

	proj, err := u.projects.GetByID(ctx, cmd.OrganizationID, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if proj == nil {
		return Response{}, ErrProjectNotFound
	}

	installationID := cmd.InstallationID
	if installationID == "" {
		if u.hostedVCSProvider == "" || u.hostedVCSInstallation == "" {
			return Response{}, fmt.Errorf("installation_id is required when hosted VCS is not configured")
		}
		hosted, err := u.installations.GetByInstallationRID(ctx, u.hostedVCSProvider, u.hostedVCSInstallation)
		if err != nil {
			return Response{}, fmt.Errorf("resolve hosted installation: %w", err)
		}
		if hosted == nil {
			return Response{}, ErrInstallationUnknown
		}
		installationID = hosted.ID
	} else {
		inst, err := u.installations.GetByID(ctx, installationID)
		if err != nil {
			return Response{}, fmt.Errorf("get installation: %w", err)
		}
		if inst == nil {
			return Response{}, ErrInstallationUnknown
		}
	}

	tmpl, err := u.templates.GetByID(ctx, cmd.TemplateID)
	if err != nil {
		return Response{}, fmt.Errorf("get template: %w", err)
	}
	if tmpl == nil {
		return Response{}, ErrTemplateNotFound
	}

	repositoryName := sanitizeRepoName(cmd.Name)
	if cmd.InstallationID == "" {
		repositoryName = cmd.OrganizationID + "__" + sanitizeRepoName(cmd.Name)
		if len(repositoryName) > 100 {
			return Response{}, fmt.Errorf("repository name with organization prefix exceeds 100 characters")
		}
	}

	stored, err := u.dispatch.Enqueue(ctx, repoinitenqueue.JobRequest{
		InstallationID: installationID,
		TemplateID:     cmd.TemplateID,
		RepositoryName: repositoryName,
		Description:    cmd.Description,
		Private:        cmd.Private,
		ProjectID:      cmd.ProjectID,
		UserID:         cmd.UserID,
		Name:           cmd.Name,
	})
	if err != nil {
		return Response{}, fmt.Errorf("enqueue: %w", err)
	}

	return Response{JobID: stored[0].ID}, nil
}
