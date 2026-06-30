package upsert

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	ProjectID string
	Name      string
	Reference string
	Value     string
}
