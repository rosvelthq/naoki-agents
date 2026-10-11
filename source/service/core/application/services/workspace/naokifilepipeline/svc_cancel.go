package naokifilepipeline

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
)

func (s *service) Cancel(ctx context.Context, request interfaces.NaokifileOperationRequest) (interfaces.NaokifileOperationOutcome, error) {
	if err := validateOperation(request); err != nil || request.EvaluationID == "" {
		return interfaces.NaokifileOperationOutcome{Code: interfaces.NaokifileOperationInvalidInput}, ErrInvalidOperation
	}
	evaluation, err := s.evaluations.Get(ctx, request.Scope.OrganizationID, request.Scope.ProjectID, request.Scope.RepositoryID, request.EvaluationID)
	if err != nil {
		return interfaces.NaokifileOperationOutcome{}, fmt.Errorf("get evaluation: %w", err)
	}
	if evaluation == nil || !evaluation.State.IsActive() {
		return interfaces.NaokifileOperationOutcome{Code: interfaces.NaokifileOperationInvalidInput}, ErrInvalidOperation
	}
	if evaluation.State != naokifile.EvaluationStateCancelRequested {
		now := time.Now().UTC()
		expectedState, expectedSequence := evaluation.State, evaluation.Sequence
		if err := naokifile.TransitionEvaluation(evaluation, expectedState, naokifile.EvaluationStateCancelRequested, expectedSequence, now); err != nil {
			return interfaces.NaokifileOperationOutcome{}, fmt.Errorf("mark cancel requested: %w", err)
		}
		evaluation, err = s.evaluations.Transition(ctx, *evaluation, expectedState, expectedSequence)
		if err != nil {
			return interfaces.NaokifileOperationOutcome{}, fmt.Errorf("persist cancel requested: %w", err)
		}
	}
	// JobQueue.Cancel is terminal today and cannot represent D-NFL-15's
	// durable RUNNING cancellation request, so this service intentionally
	// does not call it. Queue integration follows when that port exposes a
	// non-terminal cancellation-request operation.
	return interfaces.NaokifileOperationOutcome{
		Operation:  evaluation.Operation,
		Code:       interfaces.NaokifileOperationCancelRequested,
		Evaluation: evaluation,
	}, nil
}
