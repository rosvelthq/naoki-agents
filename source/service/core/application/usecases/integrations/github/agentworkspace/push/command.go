package push

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	WorkspacePath  string
	InstallationID string
	Owner          string
	Repo           string
	Branch         string
}
