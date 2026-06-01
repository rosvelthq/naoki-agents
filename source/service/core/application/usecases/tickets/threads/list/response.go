package list

import "naokiagents/service/core/application/interfaces"

type ThreadItem struct {
	ID   string
	Type string
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []ThreadItem
	Total int
}
