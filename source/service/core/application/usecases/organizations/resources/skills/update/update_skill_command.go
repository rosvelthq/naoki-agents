package update

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	SkillID     string
	Name        *string
	Description *string
	Content     *string
}
