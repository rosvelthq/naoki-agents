package send

import (
	"naokiagents/service/core/application/interfaces"
	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Events sendlib.Stream
}
