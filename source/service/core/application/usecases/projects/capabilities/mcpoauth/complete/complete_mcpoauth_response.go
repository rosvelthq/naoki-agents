package complete

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	ProjectID  string
	ServerName string
	Status     string
}
