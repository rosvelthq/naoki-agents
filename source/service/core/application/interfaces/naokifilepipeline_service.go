package interfaces

import (
	"context"

	"naokiagents/service/core/domain/naokifile"
)

// NaokifileOperationRequest carries the complete scope, actor, source, and configuration identity for one operation.
type NaokifileOperationRequest struct {
	Scope          NaokifileScope
	ActorID        string
	RevisionID     string
	Source         NaokifileSource
	Content        []byte
	ConfigHash     string
	EvaluationID   string
	JobID          string
	ReadinessInput naokifile.ReadyDerivationInput
}

type NaokifileOperationCode string

const (
	NaokifileOperationSucceeded       NaokifileOperationCode = "SUCCEEDED"
	NaokifileOperationInvalidInput    NaokifileOperationCode = "INVALID_INPUT"
	NaokifileOperationNotConfigured   NaokifileOperationCode = "NOT_CONFIGURED"
	NaokifileOperationNotImplemented  NaokifileOperationCode = "NOT_IMPLEMENTED"
	NaokifileOperationCancelRequested NaokifileOperationCode = "CANCEL_REQUESTED"
)

// NaokifileOperationOutcome is a typed operation result. Callers must classify with Code, not error text.
type NaokifileOperationOutcome struct {
	Operation     naokifile.Operation
	Code          NaokifileOperationCode
	Evaluation    *naokifile.Evaluation
	Readiness     naokifile.Readiness
	ImageRef      string
	Fingerprint   string
	LogTail       string
	EnvironmentID string
}

// NaokifilePipelineService executes or derives state for a pinned NAOKIFILE operation.
type NaokifilePipelineService interface {
	Build(ctx context.Context, request NaokifileOperationRequest) (NaokifileOperationOutcome, error)
	Smoke(ctx context.Context, request NaokifileOperationRequest) (NaokifileOperationOutcome, error)
	Run(ctx context.Context, request NaokifileOperationRequest) (NaokifileOperationOutcome, error)
	BuildServe(ctx context.Context, request NaokifileOperationRequest) (NaokifileOperationOutcome, error)
	Cancel(ctx context.Context, request NaokifileOperationRequest) (NaokifileOperationOutcome, error)
	DeriveReadiness(ctx context.Context, request NaokifileOperationRequest) (NaokifileOperationOutcome, error)
}
