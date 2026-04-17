package prepare

import "naokiagents/service/core/application/interfaces"

// Command captures the inputs the agent must provide to clone a repository
// and check out a fresh branch for a task.
type Command struct {
	interfaces.UseCaseBaseCommand
	InstallationID string
	Owner          string
	Repo           string
	BaseBranch     string
	NewBranch      string
	TaskID         string
}
