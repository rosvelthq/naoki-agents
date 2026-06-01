package listprojectmembers

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/project"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Members []project.Member
}
