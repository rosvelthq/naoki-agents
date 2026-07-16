package answer

import (
	"naokiagents/service/core/application/interfaces"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Events sessionlib.Stream
}
