// Package redrive provides the use case for manually redriving a
// terminal FAILED job back to QUEUED.
//
// A FAILED row can be redriven when [job.Redriveable] returns true.
// UNWORKABLE rows are excluded unless Force is set — they require
// explicit operator intent and are never touched by the auto-retry loop.
//
// The use case emits a structured audit log entry on every successful
// redrive so operators can trace who triggered manual interventions.
package redrive
