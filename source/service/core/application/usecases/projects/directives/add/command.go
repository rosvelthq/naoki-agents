package add

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/project"
)

type DirectiveRef struct {
	Kind    project.DirectiveKind
	Name    string
	Content string
}

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	ProjectID      string
	Directives     []DirectiveRef
}
