package createorganization

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID string
	Name      string
	Namespace string
}
