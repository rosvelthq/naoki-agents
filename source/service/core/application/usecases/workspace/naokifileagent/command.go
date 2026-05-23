package naokifileagent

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
}
