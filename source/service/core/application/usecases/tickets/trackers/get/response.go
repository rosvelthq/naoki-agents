package get

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	ID          string
	Name        string
	Alias       string
	Integration string
}
