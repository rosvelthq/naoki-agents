package interrupt

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	Interrupted bool
	LeaseHeld   bool
}
