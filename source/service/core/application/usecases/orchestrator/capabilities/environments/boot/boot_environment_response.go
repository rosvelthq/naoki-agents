package boot

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	EnvironmentID string
	Status        string
}
