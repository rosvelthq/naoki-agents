package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/supabaseintegration"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Connections []supabaseintegration.Connection
}
