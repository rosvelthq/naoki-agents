package updatebranch

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	ProjectID string
	LinkID    string
	Branch    string
}
