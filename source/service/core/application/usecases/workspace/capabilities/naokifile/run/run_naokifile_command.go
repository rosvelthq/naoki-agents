package run

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// Command runs the environment agent loop for one repository.
type Command struct {
	interfaces.UseCaseBaseCommand

	JobID  string
	RepoID string
	Log    output.Logger

	// PriorFailure is why the existing NAOKIFILE failed its last evaluation
	// (fast path); the agent repairs it instead of the repo staying FAILED.
	PriorFailure string
}
