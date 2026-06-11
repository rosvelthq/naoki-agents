package create

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/organization"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Skill organization.Skill
}
