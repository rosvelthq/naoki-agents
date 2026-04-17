package list

import "naokiagents/service/core/application/interfaces"

type LabelItem struct {
	Label string
}

type Response struct {
	interfaces.UseCaseBaseResult
	Items []LabelItem
	Total int
}
