// Package pushevent is the dispatch target for GitHub `push` webhook events.
//
// Two responsibilities:
//
//   - Async dispatch through [Dispatcher] (legacy / IP-187 placeholder).
//   - On a default-branch push, enqueue a NAOKIFILE_EVALUATION job so the
//     repo's image is rebuilt against the new tree
//     (.context/plan/IP-184/10-reevaluate-on-push.md).
//
// Both behaviors are independent: the dispatcher path is preserved for
// IP-187; the enqueue path runs whenever the use case is wired with
// installations / repos / enqueue collaborators. Either may be nil — in
// which case that path is silently skipped.
package pushevent

import (
	"context"
	"fmt"
	"log"

	"naokiagents/service/core/application/interfaces"
	enqueueeval "naokiagents/service/core/application/usecases/repos/enqueue_evaluation"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// EnqueueNaokifileEvaluation is the narrow surface this use case
// consumes from the enqueue_evaluation use case. Declared locally so
// tests can substitute a fake without building the queue graph.
type EnqueueNaokifileEvaluation interface {
	Execute(ctx context.Context, cmd enqueueeval.Command) (enqueueeval.Response, error)
}

type UseCase struct {
	dispatch      Dispatcher
	installations output.VCSInstallationRepository
	repos         output.VCSRepositoryRepository
	enqueue       EnqueueNaokifileEvaluation
}

// NewUseCase returns a push handler.
//
// dispatch may be nil — Execute then validates and logs synchronously
// (used in legacy and no-webhook-queue modes).
//
// installations / repos / enqueue may all be nil — when any one is nil,
// the NAOKIFILE_EVALUATION enqueue path is disabled and pushes flow
// through the dispatcher path only.
func NewUseCase(
	dispatch Dispatcher,
	installations output.VCSInstallationRepository,
	repos output.VCSRepositoryRepository,
	enqueue EnqueueNaokifileEvaluation,
) *UseCase {
	return &UseCase{
		dispatch:      dispatch,
		installations: installations,
		repos:         repos,
		enqueue:       enqueue,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.RepoFullName == "" || cmd.Ref == "" {
		return Response{}, fmt.Errorf("repo full name and ref are required")
	}

	if u.enqueue != nil && u.installations != nil && u.repos != nil {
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
	if _, err := u.enqueue.Execute(ctx, enqueueeval.Command{
		RepositoryID:      repo.ID,
		IdempotencySuffix: cmd.HeadSHA,
	}); err != nil {
		return fmt.Errorf("enqueue NAOKIFILE_EVALUATION: %w", err)
	}
	return nil
}
