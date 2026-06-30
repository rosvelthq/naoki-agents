package push

import (
	"context"
	"fmt"
	"log"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	naokifileenqueue "naokiagents/service/core/application/library/jobenqueue/naokifileevaluation"
	"naokiagents/service/core/domain/vcs"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.RepoFullName == "" || cmd.Ref == "" {
		return Response{}, fmt.Errorf("repo full name and ref are required")
	}

	if u.jobDispatch != nil && u.installations != nil && u.repos != nil {
		if err := u.maybeEnqueueReevaluation(ctx, cmd); err != nil {
			return Response{}, err
		}
	}

	if u.dispatch == nil {
		log.Printf("webhook: push repo=%s ref=%s head=%s forced=%v delivery=%s (no-op)",
			cmd.RepoFullName, cmd.Ref, cmd.HeadSHA, cmd.Forced, cmd.DeliveryID)
		return Response{}, nil
	}
	if err := u.dispatch.Dispatch(ctx, cmd); err != nil {
		return Response{}, err
	}
	return Response{}, nil
}

// maybeEnqueueReevaluation looks up the repo and enqueues a
// NAOKIFILE_EVALUATION when the push targets the linked repo's default
// branch. Unknown installation / unknown repo / non-default-branch /
// missing RID are normal "not ours to act on" states — silent skips,
// not errors.
func (u *UseCase) maybeEnqueueReevaluation(ctx context.Context, cmd Command) error {
	if cmd.RepositoryRID == 0 || cmd.HeadSHA == "" || cmd.InstallationID == "" {
		return nil
	}
	inst, err := u.installations.GetByInstallationRID(ctx, vcs.ProviderGitHub, cmd.InstallationID)
	if err != nil {
		return fmt.Errorf("lookup installation: %w", err)
	}
	if inst == nil {
		return nil
	}
	repo, err := u.repos.GetByInstallationAndRID(ctx, inst.ID, cmd.RepositoryRID)
	if err != nil {
		return fmt.Errorf("lookup repository: %w", err)
	}
	if repo == nil {
		return nil
	}
	if cmd.Ref != "refs/heads/"+repo.DefaultBranch {
		return nil
	}
	if u.linkLookup == nil {
		return fmt.Errorf("enqueue NAOKIFILE_EVALUATION: link lookup unavailable")
	}
	orgIDs, err := u.linkLookup.ListOrganizationIDsByRepositoryID(ctx, repo.ID)
	if err != nil {
		return fmt.Errorf("list organizations for repository: %w", err)
	}
	if len(orgIDs) == 0 {
		return nil
	}
	reqs := make([]interfaces.JobEnqueueRequest, 0, len(orgIDs))
	for _, orgID := range orgIDs {
		reqs = append(reqs, naokifileenqueue.JobRequest{
			JobConfiguration:  jobenqueue.JobConfiguration{OrgID: orgID},
			RepositoryID:      repo.ID,
			IdempotencySuffix: cmd.HeadSHA,
		})
	}
	if _, err := u.jobDispatch.Enqueue(ctx, reqs...); err != nil {
		return fmt.Errorf("enqueue NAOKIFILE_EVALUATION: %w", err)
	}
	return nil
}
