package run

import (
	"naokiagents/service/core/application/interfaces"
	agenthelpers "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/run/library"
)

// ErrRepositoryInaccessible marks permanent repository-access failures.
var ErrRepositoryInaccessible = agenthelpers.ErrRepositoryInaccessible

// IsUnworkable reports whether err is a permanent repository-access failure.
func IsUnworkable(err error) bool {
	return agenthelpers.IsUnworkable(err)
}

// Response reports whether the loop finished with a buildable image.
type Response struct {
	interfaces.UseCaseBaseResponse

	// Note is set when Succeeded is true (digest summary).
	Note string
	// Succeeded means build (+ smoke when wired) passed.
	Succeeded bool
	// FailureNote is set when Succeeded is false (for orc_job_logs.note).
	FailureNote string
}
