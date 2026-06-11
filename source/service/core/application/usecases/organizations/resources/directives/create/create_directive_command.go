package create

import (
	"naokiagents/service/core/application/interfaces"
	domorganization "naokiagents/service/core/domain/organization"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	Name           string
	Description    string
	Content        string
	Kind           domorganization.DirectiveKind
	Rel            domorganization.DirectiveRel
}
