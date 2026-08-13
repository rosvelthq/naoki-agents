package complete

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/supabaseintegration"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Connection     supabaseintegration.Connection
	OrganizationID string
	ReturnPath     string
}
