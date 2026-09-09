// Package jobclaim carries the orc_job_logs row created at Claim into Handle.
package jobclaim

import (
	"context"

	"naokiagents/service/core/domain/job"
)

type ctxKey struct{}

// WithJobLog attaches the claim-time job log to ctx.
func WithJobLog(ctx context.Context, logEntry job.JobLog) context.Context {
	return context.WithValue(ctx, ctxKey{}, logEntry)
}

// LogFrom returns the claim-time job log when present.
func LogFrom(ctx context.Context) (job.JobLog, bool) {
	logEntry, ok := ctx.Value(ctxKey{}).(job.JobLog)
	return logEntry, ok && logEntry.ID != ""
}

// LogID returns the job log id, or empty when absent.
func LogID(ctx context.Context) string {
	if logEntry, ok := LogFrom(ctx); ok {
		return logEntry.ID
	}
	return ""
}
