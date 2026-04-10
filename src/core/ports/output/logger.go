package output

import (
	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
)

type Logger interface {
	Debug(msg string, fields ...ports.Field)
	Info(msg string, fields ...ports.Field)
	Warn(msg string, fields ...ports.Field)
	Error(msg string, fields ...ports.Field)

	WithJob(jobID string) Logger
	WithPhase(phase job.Phase) Logger
}
