package run

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// Command runs the environment agent loop for one repository.
type Command struct {
	interfaces.UseCaseBaseCommand

	JobID string
	// OrganizationID is the organization of the job. Memory is read and written
	// for it and only it; empty means the run uses no memory.
	OrganizationID string
	RepoID         string
	Log            output.Logger

	// PriorFailure is why the existing NAOKIFILE failed its last evaluation
	// (fast path); the agent repairs it instead of the repo staying FAILED.
	PriorFailure string
}
