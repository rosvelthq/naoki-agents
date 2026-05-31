package orchestration

import (
	"context"
	"errors"
	"fmt"

	evalpayload "naokiagents/service/core/application/usecases/workspace/naokifileevaluation/library/payload"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

// Payload is the persisted NAOKIFILE_EVALUATION job payload.
type Payload = evalpayload.Payload

// Service is the orchestration module contract.
type Service interface {
	EnqueueEvaluation(ctx context.Context, repositoryID, idempotencySuffix string) (string, error)
}

type service struct {
	queue output.JobQueue
}

var _ Service = (*service)(nil)

func NewService(queue output.JobQueue) Service {
	return &service{queue: queue}
}

// EnqueueEvaluation enqueues a NAOKIFILE_EVALUATION job for repositoryID.
//
// On idempotency-key collision (an in-flight or queued job already
// exists for the same repo + suffix) the existing job's ID is returned.
func (s *service) EnqueueEvaluation(ctx context.Context, repositoryID, idempotencySuffix string) (string, error) {
	if repositoryID == "" {
		return "", errors.New("repository_id is required")
	}

	payloadBytes, err := evalpayload.Marshal(evalpayload.Payload{RepositoryID: repositoryID})
	if err != nil {
		return "", fmt.Errorf("marshal payload: %w", err)
	}

	newJob, err := job.New(job.KindNaokifileEvaluation, payloadBytes, idempotency(repositoryID, idempotencySuffix))
	if err != nil {
		return "", fmt.Errorf("construct job: %w", err)
	}
	newJob.LockKey = "repo:" + repositoryID

	stored, err := s.queue.Enqueue(ctx, *newJob)
	if err != nil {
		return "", fmt.Errorf("enqueue: %w", err)
	}
	return stored.ID, nil
}

func idempotency(repositoryID, suffix string) string {
	key := "repo:" + repositoryID + ":naokifile-evaluation"
	if suffix != "" {
		key += ":" + suffix
	}
	return key
}
