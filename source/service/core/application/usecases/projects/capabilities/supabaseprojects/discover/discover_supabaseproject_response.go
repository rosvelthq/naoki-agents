package discover

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/supabaseintegration"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Organizations []supabaseintegration.RemoteOrganization
	Projects      []supabaseintegration.RemoteProject
}
