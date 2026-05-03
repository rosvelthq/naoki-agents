// Package enqueue_evaluation enqueues a NAOKIFILE_EVALUATION job for a
// linked repository. The worker (step 09) consumes the job, resolves
// the NAOKIFILE, builds the image, and persists the outcome to
// repo_image_builds.
//
// Two callers exist today: the link-repo flow enqueues at link time
// (step 08, atomic with the link row) and the push-event handler
// enqueues on default-branch pushes (step 10, scoped per head SHA via
// IdempotencySuffix).
package enqueue_evaluation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

// UseCase wires the queue. It owns the idempotency-key and lock-key
// shape so callers cannot accidentally diverge.
type UseCase struct {
	queue output.JobQueue
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase constructs the use case.
func NewUseCase(queue output.JobQueue) *UseCase {
	return &UseCase{queue: queue}
}

// Execute enqueues a NAOKIFILE_EVALUATION job for cmd.RepositoryID.
//
// On idempotency-key collision (an in-flight or queued job already
// exists for the same repo + suffix) the existing job's ID is returned
// — Enqueue is the queue's contract for that.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.RepositoryID == "" {
		return Response{}, errors.New("repository_id is required")
	}

	payloadBytes, err := json.Marshal(Payload{RepositoryID: cmd.RepositoryID})
	if err != nil {
		return Response{}, fmt.Errorf("marshal payload: %w", err)
	}

	newJob, err := job.New(job.KindNaokifileEvaluation, payloadBytes, idempotencyKey(cmd.RepositoryID, cmd.IdempotencySuffix))
	if err != nil {
		return Response{}, fmt.Errorf("construct job: %w", err)
	}
	// Lock key is the resource, not the trigger: two evaluations of
	// the same repo (e.g. link + push, or two pushes back-to-back)
	// must serialize at the worker. Different repos run in parallel.
	newJob.LockKey = "repo:" + cmd.RepositoryID

	stored, err := u.queue.Enqueue(ctx, *newJob)
	if err != nil {
		return Response{}, fmt.Errorf("enqueue: %w", err)
	}
	return Response{JobID: stored.ID}, nil
}

// idempotencyKey is "repo:<id>:naokifile-evaluation" optionally suffixed
// with a per-trigger discriminator (e.g. push head SHA).
func idempotencyKey(repositoryID, suffix string) string {
	key := "repo:" + repositoryID + ":naokifile-evaluation"
	if suffix != "" {
		key += ":" + suffix
	}
	return key
}
