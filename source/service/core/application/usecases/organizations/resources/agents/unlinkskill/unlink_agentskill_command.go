package unlinkskill

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AgentID string
	SkillID string
}
