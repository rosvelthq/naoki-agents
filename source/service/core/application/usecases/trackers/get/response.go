package get

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResult
	ID          string
	Name        string
	Alias       string
	Integration string
}
