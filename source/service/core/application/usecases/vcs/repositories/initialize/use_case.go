package initialize

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// UseCase validates inputs and enqueues a REPOSITORY_INITIALIZATION job.
type UseCase struct {
	projects              output.ProjectRepository
	installations         output.VCSInstallationRepository
	templates             output.TemplateRepository
	queue                 output.JobQueue
	hostedVCSProvider     vcs.ProviderKind
	hostedVCSInstallation string
}

func NewUseCase(
	projects output.ProjectRepository,
	installations output.VCSInstallationRepository,
	templates output.TemplateRepository,
	queue output.JobQueue,
	hostedVCSProvider vcs.ProviderKind,
	hostedVCSInstallation string,
) *UseCase {
	return &UseCase{
		projects:              projects,
		installations:         installations,
		templates:             templates,
		queue:                 queue,
		hostedVCSProvider:     hostedVCSProvider,
		hostedVCSInstallation: hostedVCSInstallation,
	}
}

// payload is the JSON shape stored on the REPOSITORY_INITIALIZATION job.
type payload struct {
	InstallationID string `json:"installation_id"`
	TemplateID     string `json:"template_id"`
	RepositoryName string `json:"repository_name"`
	Description    string `json:"description"`
	Private        bool   `json:"private"`
	ProjectID      string `json:"project_id"`
	UserID         string `json:"user_id"`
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

	repositoryName := cmd.Name
	if cmd.InstallationID == "" {
		repositoryName = cmd.OrganizationID + "__" + cmd.Name
		if len(repositoryName) > 100 {
			return Response{}, fmt.Errorf("repository name with organization prefix exceeds 100 characters")
		}
	}

	payloadBytes, err := json.Marshal(payload{
		InstallationID: installationID,
		TemplateID:     cmd.TemplateID,
		RepositoryName: repositoryName,
		Description:    cmd.Description,
		Private:        cmd.Private,
		ProjectID:      cmd.ProjectID,
		UserID:         cmd.UserID,
	})
	if err != nil {
		return Response{}, fmt.Errorf("marshal payload: %w", err)
	}

	idempotency := fmt.Sprintf("project:%s:repository-initialization:%s", cmd.ProjectID, cmd.Name)
	newJob, err := job.New(job.KindRepositoryInitialization, payloadBytes, idempotency)
	if err != nil {
		return Response{}, fmt.Errorf("construct job: %w", err)
	}
	newJob.MaxAttempts = 1
	newJob.LockKey = "project:" + cmd.ProjectID

	stored, err := u.queue.Enqueue(ctx, *newJob)
	if err != nil {
		return Response{}, fmt.Errorf("enqueue: %w", err)
	}

	return Response{JobID: stored.ID}, nil
}
