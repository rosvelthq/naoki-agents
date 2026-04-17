package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/project"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	ProjectID      string
	Kind           *project.DirectiveKind
	Offset         int
	Limit          int
}
