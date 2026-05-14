package listorganizations

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/organization"
)

type Response struct {
	interfaces.UseCaseBaseResult
	Items []organization.OrganizationWithMembership
}
