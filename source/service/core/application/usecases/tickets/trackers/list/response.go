package list

import "naokiagents/service/core/application/interfaces"

type TrackerSummary struct {
	ID          string
	Name        string
	Alias       string
	Integration string
}

type Response struct {
	interfaces.UseCaseBaseResult
	Items []TrackerSummary
	Total int
}
