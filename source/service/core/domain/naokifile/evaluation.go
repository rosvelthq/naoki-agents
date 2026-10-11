package naokifile

import (
	"errors"
	"time"
)

// Operation is a durable Lab/automatic action over a pinned revision.
type Operation string

const (
	OperationBuild      Operation = "BUILD"
	OperationSmoke      Operation = "SMOKE"
	OperationRun        Operation = "RUN"
	OperationBuildServe Operation = "BUILD_SERVE"
	OperationAutomatic  Operation = "AUTOMATIC"
)

var validOperations = map[Operation]bool{
	OperationBuild:      true,
	OperationSmoke:      true,
	OperationRun:        true,
	OperationBuildServe: true,
	OperationAutomatic:  true,
}

func (o Operation) IsValid() bool { return validOperations[o] }
func (o Operation) String() string { return string(o) }

// EvaluationState is the durable lifecycle of one evaluation.
type EvaluationState string

const (
	EvaluationStateQueued                 EvaluationState = "QUEUED"
	EvaluationStateRunning                EvaluationState = "RUNNING"
	EvaluationStateCancelRequested        EvaluationState = "CANCEL_REQUESTED"
	EvaluationStateAwaitingApproval       EvaluationState = "AWAITING_APPROVAL"
	EvaluationStateAwaitingConfiguration  EvaluationState = "AWAITING_CONFIGURATION"
	EvaluationStateReady                  EvaluationState = "READY"
	EvaluationStateFailed                 EvaluationState = "FAILED"
	EvaluationStateUnworkable             EvaluationState = "UNWORKABLE"
	EvaluationStateCancelled              EvaluationState = "CANCELLED"
	EvaluationStateStale                  EvaluationState = "STALE"
)

var validEvaluationStates = map[EvaluationState]bool{
	EvaluationStateQueued:                true,
	EvaluationStateRunning:               true,
	EvaluationStateCancelRequested:       true,
	EvaluationStateAwaitingApproval:      true,
	EvaluationStateAwaitingConfiguration: true,
	EvaluationStateReady:                 true,
	EvaluationStateFailed:                true,
	EvaluationStateUnworkable:            true,
	EvaluationStateCancelled:             true,
	EvaluationStateStale:                 true,
}

func (s EvaluationState) IsValid() bool { return validEvaluationStates[s] }
func (s EvaluationState) String() string { return string(s) }

func (s EvaluationState) IsTerminal() bool {
	switch s {
	case EvaluationStateReady, EvaluationStateFailed, EvaluationStateUnworkable,
		EvaluationStateCancelled, EvaluationStateStale:
		return true
	default:
		return false
	}
}

func (s EvaluationState) IsActive() bool {
	switch s {
	case EvaluationStateQueued, EvaluationStateRunning, EvaluationStateCancelRequested,
		EvaluationStateAwaitingApproval, EvaluationStateAwaitingConfiguration:
		return true
	default:
		return false
	}
}

// EvaluationPhase is a closed progress phase within an evaluation.
type EvaluationPhase string

const (
	PhaseResolving         EvaluationPhase = "RESOLVING"
	PhaseValidating        EvaluationPhase = "VALIDATING"
	PhaseBuilding          EvaluationPhase = "BUILDING"
	PhaseVerifying         EvaluationPhase = "VERIFYING"
	PhasePublishing        EvaluationPhase = "PUBLISHING"
	PhasePreparingRuntime  EvaluationPhase = "PREPARING_RUNTIME"
	PhaseSetup             EvaluationPhase = "SETUP"
	PhaseSmoking           EvaluationPhase = "SMOKING"
	PhaseRunningWorkflow   EvaluationPhase = "RUNNING_WORKFLOW"
	PhaseServing           EvaluationPhase = "SERVING"
	PhaseFinalizing        EvaluationPhase = "FINALIZING"
)

var validEvaluationPhases = map[EvaluationPhase]bool{
	PhaseResolving:        true,
	PhaseValidating:       true,
	PhaseBuilding:         true,
	PhaseVerifying:        true,
	PhasePublishing:       true,
	PhasePreparingRuntime: true,
	PhaseSetup:            true,
	PhaseSmoking:          true,
	PhaseRunningWorkflow:  true,
	PhaseServing:          true,
	PhaseFinalizing:       true,
}

func (p EvaluationPhase) IsValid() bool { return validEvaluationPhases[p] }
func (p EvaluationPhase) String() string { return string(p) }

// ErrInvalidEvaluationTransition is returned for illegal state changes.
var ErrInvalidEvaluationTransition = errors.New("invalid naokifile evaluation transition")

// Evaluation is one durable operation over a pinned revision.
type Evaluation struct {
	ID                   string
	OrganizationID       string
	ProjectID            string
	RepositoryID         string
	RevisionID           string
	RetryOfEvaluationID  string
	Operation            Operation
	State                EvaluationState
	Phase                EvaluationPhase
	Sequence             int64
	IdempotencyKey       string
	DocumentHash         string
	ImageFingerprint     string
	BaseCommitSHA        string
	ConfigHash           string
	JobID                string
	ImageBuildID         string
	EnvironmentID        string
	ErrorCode            string
	ErrorSummary         string
	LogTail              string
	RequestedByAccountID string
	CreatedAt            time.Time
	StartedAt            *time.Time
	FinishedAt           *time.Time
	CancelledAt          *time.Time
}
