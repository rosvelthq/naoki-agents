package link

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/supabaseintegration"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Link supabaseintegration.ProjectLink
}
