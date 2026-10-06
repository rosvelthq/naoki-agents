package evaluate

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"

	"naokiagents/service/core/application/library/jobenqueue"
	naokifileenqueue "naokiagents/service/core/application/library/jobenqueue/naokifileevaluation"
	"naokiagents/service/core/domain/job"
)

// Execute re-runs the NAOKIFILE evaluation of the link's repository on
// demand. Linking and pushes to the default branch are the only other
// triggers, so this is the way out of a failed (or never run) setup.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.ProjectID == "" || cmd.LinkID == "" || cmd.AccountID == "" {
		return Response{}, errors.New("project id, link id, and account id are required")
	}

	proj, err := u.projects.GetByID(ctx, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if proj == nil {
		return Response{}, ErrProjectNotFound
	}

	link, err := u.links.GetByID(ctx, cmd.LinkID)
	if err != nil {
		return Response{}, fmt.Errorf("get link: %w", err)
	}
	if link == nil || link.ProjectID != cmd.ProjectID {
		return Response{}, ErrLinkNotFound
	}

	// One evaluation per repository and organization at a time: the dispatch
	// scopes the lock key by organization, so only this organization's jobs
	// count. Checking first is not atomic with the enqueue; two concurrent
	// retries can both enqueue, and the lock key still keeps them from
	// running at once.
	active, err := u.queue.ListByKeys(ctx, []string{job.RepositoryKey(link.RepositoryID)}, true)
	if err != nil {
		return Response{}, fmt.Errorf("list active repository jobs: %w", err)
	}
	for _, j := range active {
		if j.Kind == job.KindNaokifileEvaluation && j.OrganizationID == proj.OrganizationID {
			return Response{Status: StatusAlreadyRunning}, nil
		}
	}

	suffix, err := retrySuffix()
	if err != nil {
		return Response{}, err
	}
	if _, err := u.jobDispatch.Enqueue(ctx, naokifileenqueue.JobRequest{
		JobConfiguration:  jobenqueue.JobConfiguration{OrgID: proj.OrganizationID},
		RepositoryID:      link.RepositoryID,
		IdempotencySuffix: suffix,
	}); err != nil {
		return Response{}, fmt.Errorf("enqueue naokifile evaluation: %w", err)
	}
	return Response{Status: StatusQueued}, nil
}

// retrySuffix makes each retry its own job, even when an earlier
// evaluation of the repository already finished under the default key.
func retrySuffix() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate retry suffix: %w", err)
	}
	return "retry-" + hex.EncodeToString(b[:]), nil
}
