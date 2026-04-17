package commit

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	WorkspacePath string
	Message       string
}
