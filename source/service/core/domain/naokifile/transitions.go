package naokifile

import "time"

// evaluationTransitions encodes allowed EvaluationState edges.
// Retry always creates a new evaluation row; terminal → QUEUED is not allowed on the same row.
var evaluationTransitions = map[EvaluationState][]EvaluationState{
	EvaluationStateQueued: {
		EvaluationStateRunning,
		EvaluationStateCancelRequested,
		EvaluationStateAwaitingApproval,
		EvaluationStateAwaitingConfiguration,
		EvaluationStateReady,
		EvaluationStateFailed,
		EvaluationStateUnworkable,
		EvaluationStateCancelled,
		EvaluationStateStale,
	},
	EvaluationStateRunning: {
		EvaluationStateCancelRequested,
		EvaluationStateAwaitingApproval,
		EvaluationStateAwaitingConfiguration,
		EvaluationStateReady,
		EvaluationStateFailed,
		EvaluationStateUnworkable,
		EvaluationStateCancelled,
		EvaluationStateStale,
	},
	EvaluationStateCancelRequested: {
		EvaluationStateCancelled,
		EvaluationStateFailed,
	},
	EvaluationStateAwaitingApproval: {
		EvaluationStateQueued, // after accept + explicit Evaluate (new run may reuse flow)
	},
	EvaluationStateAwaitingConfiguration: {
		EvaluationStateQueued,
	},
	EvaluationStateFailed: {
		EvaluationStateQueued,
	},
}

// CanTransitionTo reports whether from → next is allowed on the same evaluation row.
func (s EvaluationState) CanTransitionTo(next EvaluationState) bool {
	if s == next {
		return true
	}
	for _, allowed := range evaluationTransitions[s] {
		if allowed == next {
			return true
		}
	}
	return false
}

// TransitionEvaluation applies an expected-state/sequence CAS-style transition.
// sequence must equal e.Sequence; on success Sequence is incremented.
func TransitionEvaluation(e *Evaluation, expected EvaluationState, next EvaluationState, sequence int64, at time.Time) error {
	if e == nil {
		return ErrInvalidEvaluationTransition
	}
	if e.State != expected || e.Sequence != sequence {
		return ErrInvalidEvaluationTransition
	}
	if !expected.CanTransitionTo(next) {
		return ErrInvalidEvaluationTransition
	}
	if expected == next {
		return nil
	}
	e.State = next
	e.Sequence++
	switch next {
	case EvaluationStateRunning:
		if e.StartedAt == nil {
			e.StartedAt = &at
		}
	case EvaluationStateCancelled:
		e.CancelledAt = &at
		e.FinishedAt = &at
	case EvaluationStateReady, EvaluationStateFailed, EvaluationStateUnworkable, EvaluationStateStale:
		e.FinishedAt = &at
	}
	return nil
}
