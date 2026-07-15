package list

import "naokiagents/service/core/application/interfaces"

type VariableItem struct {
	Name        string
	Value       string
	Sensitive   bool
	Reference   string
	ValueTarget string
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Variables []VariableItem
}
