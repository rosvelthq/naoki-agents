package retry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"naokiagents/service/core/application/library/jobenqueue"
	repoinitenqueue "naokiagents/service/core/application/library/jobenqueue/repositoryinitialization"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/vcs"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.ProjectID == "" || cmd.SetupID == "" {
		return Response{}, errors.New("project and setup are required")
	}
	proj, err := u.projects.GetByID(ctx, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if proj == nil {
		return Response{}, ErrSetupNotFound
	}
	setup, err := u.setups.GetByID(ctx, cmd.SetupID)
	if err != nil {
		return Response{}, fmt.Errorf("get link setup: %w", err)
	}
	if setup == nil || setup.ProjectID != cmd.ProjectID {
		return Response{}, ErrSetupNotFound
	}
	if setup.LinkID != "" || setup.JobID == "" {
		return Response{}, ErrNotRetryable
	}

	failed, err := u.jobs.GetByID(ctx, setup.JobID)
	if err != nil {
		return Response{}, fmt.Errorf("get setup job: %w", err)
	}
	// Same rule the list applies: failed when the setup says so, or when its
	// job is over although the setup never heard how.
	if failed == nil || failed.Status != job.StatusFinished {
		return Response{}, ErrNotRetryable
	}
	var original repoinitenqueue.JobPayload
	if err := json.Unmarshal(failed.Payload, &original); err != nil {
		return Response{}, fmt.Errorf("read setup job payload: %w", err)
	}

	if err := u.setups.Advance(ctx, setup.ID, vcs.LinkSetupQueued, "", ""); err != nil {
		return Response{}, fmt.Errorf("reset link setup: %w", err)
	}
	stored, err := u.dispatch.Enqueue(ctx, repoinitenqueue.JobRequest{
		JobConfiguration: jobenqueue.JobConfiguration{OrgID: proj.OrganizationID},
		InstallationID:   original.InstallationID,
		TemplateID:       original.TemplateID,
		RepositoryName:   original.RepositoryName,
		Description:      original.Description,
		Private:          original.Private,
		ProjectID:        cmd.ProjectID,
		UserID:           original.UserID,
		Name:             original.RepositoryName,
		SetupID:          setup.ID,
	})
	if err != nil || len(stored) == 0 {
		_ = u.setups.Advance(ctx, setup.ID, vcs.LinkSetupFailed, "could not queue the repository creation", "")
		if err == nil {
			err = errors.New("no job returned")
		}
		return Response{}, fmt.Errorf("enqueue: %w", err)
	}
	if err := u.setups.SetJob(ctx, setup.ID, stored[0].ID); err != nil {
		return Response{}, fmt.Errorf("record link setup job: %w", err)
	}
	return Response{SetupID: setup.ID, JobID: stored[0].ID}, nil
}
