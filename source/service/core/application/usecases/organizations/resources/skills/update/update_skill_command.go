package update

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	SkillID        string
	Name           *string
	Description    *string
	Content        *string
}
