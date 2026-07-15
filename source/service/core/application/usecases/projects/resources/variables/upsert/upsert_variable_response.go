package upsert

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	Name        string
	Value       string
	Sensitive   bool
	Reference   string
	ValueTarget string
}
