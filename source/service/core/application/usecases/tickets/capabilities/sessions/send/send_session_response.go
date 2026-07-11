package send

import (
	"naokiagents/service/core/application/interfaces"
	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/send/library"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Events sendlib.Stream
}
