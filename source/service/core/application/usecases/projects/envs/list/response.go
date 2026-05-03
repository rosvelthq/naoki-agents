package list

import "naokiagents/service/core/application/interfaces"

type EnvItem struct {
	Name  string
	Value string
}

type Response struct {
	interfaces.UseCaseBaseResult
	Envs []EnvItem
}
