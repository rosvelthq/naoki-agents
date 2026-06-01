package list

import "naokiagents/service/core/application/interfaces"

type LabelItem struct {
	Label string
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []LabelItem
	Total int
}
