package interfaces

import (
	"context"
	"errors"
	"time"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

type WorkerHandlerResult struct {
	Status job.LogStatus
	Note   string
}

// WorkerHandler is implemented by queue job handlers (see adapters/workers Pool).
type WorkerHandler interface {
	Kind() job.Kind
	IsHandleable(ctx context.Context, j job.Job) (WorkerReadyResult, error)
	Handle(ctx context.Context, j job.Job) (WorkerHandlerResult, error)
}

type WorkerBlockKind int

const (
	WorkerBlockMinor WorkerBlockKind = iota
	WorkerBlockCritical
)

type WorkerReadyResult struct {
	Pass           bool
	Reason         string
	BlockKind      WorkerBlockKind
	SnoozeDuration time.Duration // used when BlockKind is WorkerBlockMinor
}

func IsWorkerCrashClass(err error) bool {
	switch {
	case errors.Is(err, output.ErrRuntimeUnavailable):
		return true
	case errors.Is(err, output.ErrResourceExhausted):
		return true
	case errors.Is(err, output.ErrInfrastructure):
		return true
	default:
		return false
	}
}
