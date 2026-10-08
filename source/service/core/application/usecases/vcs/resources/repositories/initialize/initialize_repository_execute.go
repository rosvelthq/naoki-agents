package initialize

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/jobenqueue"
	repoinitenqueue "naokiagents/service/core/application/library/jobenqueue/repositoryinitialization"
	"naokiagents/service/core/domain/vcs"
)

const maxRepoDescriptionLen = 350

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.UserID == "" || cmd.ProjectID == "" {
		return Response{}, fmt.Errorf("user, organization and project are required")
	}
	if cmd.TemplateID == "" || cmd.Name == "" {
		return Response{}, fmt.Errorf("template_id and name are required")
	}

	proj, err := u.projects.GetByID(ctx, cmd.ProjectID)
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
		repositoryName = proj.OrganizationID + "__" + sanitizeRepoName(cmd.Name)
		if len(repositoryName) > 100 {
			return Response{}, fmt.Errorf("repository name with organization prefix exceeds 100 characters")
		}
	}

	setupID := ""
	if u.setups != nil {
		setupID, err = u.setups.Create(ctx, vcs.LinkSetup{
			ProjectID:       cmd.ProjectID,
			TemplateID:      cmd.TemplateID,
			RepositoryName:  repositoryName,
			Stage:           vcs.LinkSetupQueued,
			CreatedByUserID: cmd.UserID,
		})
		if err != nil {
			return Response{}, fmt.Errorf("create link setup: %w", err)
		}
	}

	stored, err := u.dispatch.Enqueue(ctx, repoinitenqueue.JobRequest{
		JobConfiguration: jobenqueue.JobConfiguration{OrgID: proj.OrganizationID},
		InstallationID:   installationID,
		TemplateID:       cmd.TemplateID,
		RepositoryName:   repositoryName,
		Description:      clampDescription(cmd.Description),
		Private:          cmd.Private,
		ProjectID:        cmd.ProjectID,
		UserID:           cmd.UserID,
		Name:             cmd.Name,
		SetupID:          setupID,
	})
	if err != nil {
		if setupID != "" {
			_ = u.setups.Advance(ctx, setupID, vcs.LinkSetupFailed, "could not queue the repository creation", "")
		}
		return Response{}, fmt.Errorf("enqueue: %w", err)
	}
	if len(stored) == 0 {
		return Response{}, fmt.Errorf("enqueue: no job returned")
	}
	jobID := stored[0].ID
	if setupID != "" {
		setupID, err = u.attachSetup(ctx, setupID, stored[0].Payload, jobID)
		if err != nil {
			return Response{}, err
		}
	}

	return Response{JobID: jobID, SetupID: setupID}, nil
}

// attachSetup ties the new setup to its job. Enqueue is idempotent: a second
// click while the same repository is still being created returns the job
// already queued, which advances the setup made by the first click — so this
// one is dropped and that one returned.
func (u *UseCase) attachSetup(ctx context.Context, setupID string, jobPayload []byte, jobID string) (string, error) {
	var queued repoinitenqueue.JobPayload
	if err := json.Unmarshal(jobPayload, &queued); err == nil && queued.SetupID != "" && queued.SetupID != setupID {
		if err := u.setups.Remove(ctx, setupID); err != nil {
			return "", fmt.Errorf("remove duplicate link setup: %w", err)
		}
		return queued.SetupID, nil
	}
	if err := u.setups.SetJob(ctx, setupID, jobID); err != nil {
		return "", fmt.Errorf("record link setup job: %w", err)
	}
	return setupID, nil
}

func clampDescription(desc string) string {
	desc = strings.TrimSpace(desc)
	if len([]rune(desc)) <= maxRepoDescriptionLen {
		return desc
	}
	r := []rune(desc)
	return strings.TrimSpace(string(r[:maxRepoDescriptionLen-1])) + "…"
}
