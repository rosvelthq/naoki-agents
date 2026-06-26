package send

import (
	"naokiagents/service/core/application/interfaces"
	sendlib "naokiagents/service/core/application/usecases/chat/capabilities/messages/send/library"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Events sendlib.Stream
}
