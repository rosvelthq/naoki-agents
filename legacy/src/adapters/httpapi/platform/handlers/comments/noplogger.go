package comments

import (
	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// nopLogger is a no-op logger used when no logger is provided.
type nopLogger struct{}

func (n *nopLogger) Debug(_ string, _ ...ports.Field)    {}
func (n *nopLogger) Info(_ string, _ ...ports.Field)     {}
func (n *nopLogger) Warn(_ string, _ ...ports.Field)     {}
func (n *nopLogger) Error(_ string, _ ...ports.Field)    {}
func (n *nopLogger) WithJob(_ string) output.Logger      { return n }
func (n *nopLogger) WithPhase(_ job.Phase) output.Logger { return n }
