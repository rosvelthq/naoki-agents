package list

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []ProjectItem
	Total int
}

type ProjectItem struct {
	ID           string
	Name         string
	Repositories int
}
