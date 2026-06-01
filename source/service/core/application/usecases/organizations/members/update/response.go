package updateorgmember

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/organization"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Member organization.Member
}
