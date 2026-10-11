package output

import (
	"context"

	"naokiagents/service/core/domain/naokifile"
)

// NaokifileEvaluationRepository persists durable operations over pinned revisions.
type NaokifileEvaluationRepository interface {
	Create(ctx context.Context, evaluation naokifile.Evaluation) (*naokifile.Evaluation, error)
	Get(ctx context.Context, organizationID, projectID, repositoryID, evaluationID string) (*naokifile.Evaluation, error)
	List(ctx context.Context, organizationID, projectID, repositoryID string) ([]naokifile.Evaluation, error)
	Transition(
		ctx context.Context,
		evaluation naokifile.Evaluation,
		expectedState naokifile.EvaluationState,
		expectedSequence int64,
	) (*naokifile.Evaluation, error)
}
