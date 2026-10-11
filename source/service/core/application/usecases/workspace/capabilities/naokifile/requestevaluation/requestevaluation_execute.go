package requestevaluation

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/application/library/jobenqueue"
	naokifileenqueue "naokiagents/service/core/application/library/jobenqueue/naokifileevaluation"
	"naokiagents/service/core/application/library/naokifileconfighash"
	"naokiagents/service/core/domain/naokifile"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" || cmd.ProjectID == "" || cmd.RepositoryID == "" || cmd.RevisionID == "" || cmd.IdempotencyKey == "" {
		return Response{}, fmt.Errorf("organization_id, project_id, repository_id, revision_id and idempotency_key are required")
	}
	if !cmd.Operation.IsValid() || cmd.Operation == naokifile.OperationAutomatic {
		return Response{}, fmt.Errorf("operation must be BUILD, SMOKE, RUN or BUILD_SERVE")
	}

	existing, err := u.evaluations.List(ctx, cmd.OrganizationID, cmd.ProjectID, cmd.RepositoryID)
	if err != nil {
		return Response{}, fmt.Errorf("list evaluations: %w", err)
	}
	for i := range existing {
		ev := existing[i]
		if ev.IdempotencyKey == cmd.IdempotencyKey {
			return Response{Evaluation: &ev, JobID: ev.JobID, Enqueued: ev.JobID != ""}, nil
		}
	}

	rev, err := u.revisions.Get(ctx, cmd.OrganizationID, cmd.ProjectID, cmd.RepositoryID, cmd.RevisionID)
	if err != nil {
		return Response{}, fmt.Errorf("get revision: %w", err)
	}
	if rev == nil {
		return Response{}, fmt.Errorf("revision not found")
	}

	configHash := cmd.ConfigHash
	if configHash == "" {
		// Stable empty-config identity until project variable markers are wired into Lab request.
		configHash = naokifileconfighash.Hash(nil)
	}

	now := time.Now().UTC()
	created, err := u.evaluations.Create(ctx, naokifile.Evaluation{
		OrganizationID:       cmd.OrganizationID,
		ProjectID:            cmd.ProjectID,
		RepositoryID:         cmd.RepositoryID,
		RevisionID:           rev.ID,
		Operation:            cmd.Operation,
		State:                naokifile.EvaluationStateQueued,
		Phase:                naokifile.PhaseResolving,
		Sequence:             0,
		IdempotencyKey:       cmd.IdempotencyKey,
		DocumentHash:         rev.DocumentHash,
		ImageFingerprint:     rev.ImageFingerprint,
		BaseCommitSHA:        rev.BaseCommitSHA,
		ConfigHash:           configHash,
		RequestedByAccountID: cmd.RequestedByAccountID,
		CreatedAt:            now,
	})
	if err != nil {
		return Response{}, fmt.Errorf("create evaluation: %w", err)
	}

	stored, err := u.dispatch.Enqueue(ctx, naokifileenqueue.JobRequest{
		JobConfiguration:  jobenqueue.JobConfiguration{OrgID: cmd.OrganizationID},
		RepositoryID:      cmd.RepositoryID,
		IdempotencySuffix: cmd.IdempotencyKey,
		Payload: naokifileenqueue.JobPayload{
			RepositoryID:   cmd.RepositoryID,
			OrganizationID: cmd.OrganizationID,
			ProjectID:      cmd.ProjectID,
			RevisionID:     rev.ID,
			EvaluationID:   created.ID,
			Operation:      string(cmd.Operation),
			DocumentHash:   rev.DocumentHash,
			BaseCommitSHA:  rev.BaseCommitSHA,
			ConfigHash:     configHash,
		},
	})
	if err != nil {
		return Response{}, fmt.Errorf("enqueue evaluation: %w", err)
	}
	jobID := ""
	if len(stored) > 0 {
		jobID = stored[0].ID
		created.JobID = jobID
	}
	return Response{Evaluation: created, JobID: jobID, Enqueued: jobID != ""}, nil
}
