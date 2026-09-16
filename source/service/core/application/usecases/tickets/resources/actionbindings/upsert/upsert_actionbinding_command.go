package upsert

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	ProjectID  string
	ActionKind string
	Enabled    bool
}
