package updateprojectmember

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	ProjectID string
	AccountID string
	RoleName  string
}
